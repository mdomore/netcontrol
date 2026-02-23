package controlplane

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/mdomore/netcontrol/internal/shared"
)

func validateCandidatePolicy(policy shared.Policy, cfg Config) (errs []shared.ValidationIssue, warns []shared.ValidationIssue) {
	if strings.TrimSpace(policy.Version) == "" {
		errs = append(errs, issue("VALIDATION_ERROR", "policy version is required", "error", "version"))
	}
	if strings.TrimSpace(policy.PolicyID) == "" {
		warns = append(warns, issue("VALIDATION_WARNING", "policy_id is empty (recommended for traceability)", "warning", "policy_id"))
	}

	errs = append(errs, validateDefaultPolicy(policy.DefaultPolicy)...)

	networkByID := make(map[string]shared.NetworkObject, len(policy.Objects.Network))
	for _, obj := range policy.Objects.Network {
		if strings.TrimSpace(obj.ID) != "" {
			networkByID[obj.ID] = obj
		}
	}

	fqdnByID := make(map[string]shared.FQDNObject, len(policy.Objects.FQDN))
	for _, obj := range policy.Objects.FQDN {
		if strings.TrimSpace(obj.ID) != "" {
			fqdnByID[obj.ID] = obj
		}
	}

	serviceByID := make(map[string]shared.ServiceObject, len(policy.Objects.Service))
	for _, obj := range policy.Objects.Service {
		if strings.TrimSpace(obj.ID) != "" {
			serviceByID[obj.ID] = obj
		}
	}

	seenPriority := make(map[int]string, len(policy.Rules))
	for idx, rule := range policy.Rules {
		fieldPrefix := fmt.Sprintf("rules[%d]", idx)
		if rule.Priority <= 0 {
			errs = append(errs, issue("VALIDATION_ERROR", "rule priority must be > 0", "error", fieldPrefix+".priority"))
		}
		if existingID, exists := seenPriority[rule.Priority]; exists {
			errs = append(errs, issue("VALIDATION_ERROR", fmt.Sprintf("duplicate rule priority %d (rules %s and %s)", rule.Priority, existingID, rule.ID), "error", fieldPrefix+".priority"))
		} else {
			seenPriority[rule.Priority] = rule.ID
		}

		if strings.TrimSpace(rule.Chain) == "" {
			errs = append(errs, issue("VALIDATION_ERROR", "rule chain is required", "error", fieldPrefix+".chain"))
		}
		if strings.TrimSpace(rule.Table) == "" {
			errs = append(errs, issue("VALIDATION_ERROR", "rule table is required", "error", fieldPrefix+".table"))
		}

		action := strings.ToLower(strings.TrimSpace(rule.Action))
		if action != "accept" && action != "drop" && action != "reject" && action != "log" {
			errs = append(errs, issue("VALIDATION_ERROR", fmt.Sprintf("unsupported action %q", rule.Action), "error", fieldPrefix+".action"))
		}
		errs = append(errs, validateRuleTargeting(rule, fieldPrefix)...)

		errs = append(errs, validateObjectReferences(rule, networkByID, fqdnByID, serviceByID, fieldPrefix)...)
	}

	errs = append(errs, validateLockoutRisks(policy, cfg, networkByID, serviceByID)...)
	return errs, warns
}

func validateRuleTargeting(rule shared.Rule, fieldPrefix string) []shared.ValidationIssue {
	scope := strings.ToLower(strings.TrimSpace(rule.TargetScope))
	if scope == "" {
		scope = "all"
	}
	ref := strings.TrimSpace(rule.TargetRef)
	switch scope {
	case "all":
		return nil
	case "group", "agent":
		if ref == "" {
			return []shared.ValidationIssue{
				issue(
					"VALIDATION_ERROR",
					fmt.Sprintf("target_ref is required for target_scope=%s", scope),
					"error",
					fieldPrefix+".target_ref",
				),
			}
		}
		return nil
	default:
		return []shared.ValidationIssue{
			issue(
				"VALIDATION_ERROR",
				fmt.Sprintf("target_scope %q is invalid", rule.TargetScope),
				"error",
				fieldPrefix+".target_scope",
			),
		}
	}
}

func validateDefaultPolicy(dp shared.DefaultPolicy) []shared.ValidationIssue {
	out := make([]shared.ValidationIssue, 0, 3)
	out = append(out, validateDefaultPolicyAction("default_policy.input", dp.Input)...)
	out = append(out, validateDefaultPolicyAction("default_policy.forward", dp.Forward)...)
	out = append(out, validateDefaultPolicyAction("default_policy.output", dp.Output)...)
	return out
}

func validateDefaultPolicyAction(field, action string) []shared.ValidationIssue {
	clean := strings.ToLower(strings.TrimSpace(action))
	if clean == "accept" || clean == "drop" || clean == "reject" {
		return nil
	}
	return []shared.ValidationIssue{
		issue("VALIDATION_ERROR", fmt.Sprintf("%s must be accept, drop, or reject", field), "error", field),
	}
}

func validateObjectReferences(
	rule shared.Rule,
	networkByID map[string]shared.NetworkObject,
	fqdnByID map[string]shared.FQDNObject,
	serviceByID map[string]shared.ServiceObject,
	fieldPrefix string,
) []shared.ValidationIssue {
	out := make([]shared.ValidationIssue, 0)

	if strings.ToLower(strings.TrimSpace(rule.Source.Type)) == "object" {
		id := strings.TrimSpace(rule.Source.Value)
		if _, ok := networkByID[id]; !ok {
			if _, fqdnOK := fqdnByID[id]; !fqdnOK {
				out = append(out, issue("VALIDATION_ERROR", fmt.Sprintf("source object %q not found", id), "error", fieldPrefix+".source.value"))
			}
		}
	}
	if strings.ToLower(strings.TrimSpace(rule.Destination.Type)) == "object" {
		id := strings.TrimSpace(rule.Destination.Value)
		if _, ok := networkByID[id]; !ok {
			if _, fqdnOK := fqdnByID[id]; !fqdnOK {
				out = append(out, issue("VALIDATION_ERROR", fmt.Sprintf("destination object %q not found", id), "error", fieldPrefix+".destination.value"))
			}
		}
	}
	if strings.ToLower(strings.TrimSpace(rule.Service.Type)) == "object" {
		id := strings.TrimSpace(rule.Service.Value)
		if _, ok := serviceByID[id]; !ok {
			out = append(out, issue("VALIDATION_ERROR", fmt.Sprintf("service object %q not found", id), "error", fieldPrefix+".service.value"))
		}
	}

	return out
}

func validateLockoutRisks(
	policy shared.Policy,
	cfg Config,
	networkByID map[string]shared.NetworkObject,
	serviceByID map[string]shared.ServiceObject,
) []shared.ValidationIssue {
	out := make([]shared.ValidationIssue, 0)
	for _, cidr := range cfg.SSHAllowCIDRs {
		clean := strings.TrimSpace(cidr)
		if clean == "" {
			continue
		}
		if !hasInputAcceptForCIDRPort(policy.Rules, networkByID, serviceByID, clean, cfg.SSHPort) {
			out = append(out, issue(
				"LOCKOUT_RISK_DETECTED",
				fmt.Sprintf("no input accept rule allows tcp/%d from %s", cfg.SSHPort, clean),
				"error",
				"rules",
			))
		}
	}
	for _, cidr := range cfg.APIAllowCIDRs {
		clean := strings.TrimSpace(cidr)
		if clean == "" {
			continue
		}
		if !hasInputAcceptForCIDRPort(policy.Rules, networkByID, serviceByID, clean, cfg.APIPort) {
			out = append(out, issue(
				"LOCKOUT_RISK_DETECTED",
				fmt.Sprintf("no input accept rule allows tcp/%d from %s", cfg.APIPort, clean),
				"error",
				"rules",
			))
		}
	}
	return out
}

func hasInputAcceptForCIDRPort(
	rules []shared.Rule,
	networkByID map[string]shared.NetworkObject,
	serviceByID map[string]shared.ServiceObject,
	requiredCIDR string,
	requiredPort int,
) bool {
	requiredPrefix, err := netip.ParsePrefix(requiredCIDR)
	if err != nil {
		return false
	}
	requiredPrefix = requiredPrefix.Masked()

	for _, rule := range rules {
		if strings.ToLower(strings.TrimSpace(rule.Chain)) != "input" {
			continue
		}
		if strings.ToLower(strings.TrimSpace(rule.Action)) != "accept" {
			continue
		}
		if !sourceOverlapsPrefix(rule.Source, networkByID, requiredPrefix) {
			continue
		}
		if !destinationAllowsHost(rule.Destination) {
			continue
		}
		if !serviceAllowsPort(rule.Service, serviceByID, requiredPort) {
			continue
		}
		return true
	}
	return false
}

func sourceOverlapsPrefix(source shared.ObjectRef, networkByID map[string]shared.NetworkObject, required netip.Prefix) bool {
	switch strings.ToLower(strings.TrimSpace(source.Type)) {
	case "", "any":
		return true
	case "network":
		return networkExprOverlapsPrefix(source.Value, required)
	case "object":
		obj, ok := networkByID[strings.TrimSpace(source.Value)]
		if !ok {
			return false
		}
		for _, v := range obj.Values {
			if networkExprOverlapsPrefix(v, required) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func destinationAllowsHost(destination shared.ObjectRef) bool {
	switch strings.ToLower(strings.TrimSpace(destination.Type)) {
	case "", "any":
		return true
	default:
		return false
	}
}

func serviceAllowsPort(serviceRef shared.ObjectRef, serviceByID map[string]shared.ServiceObject, requiredPort int) bool {
	switch strings.ToLower(strings.TrimSpace(serviceRef.Type)) {
	case "", "any":
		return true
	case "object":
		service, ok := serviceByID[strings.TrimSpace(serviceRef.Value)]
		if !ok {
			return false
		}
		proto := strings.ToLower(strings.TrimSpace(service.Protocol))
		if proto != "" && proto != "tcp" && proto != "all" {
			return false
		}
		if len(service.Ports) == 0 {
			return proto == "all"
		}
		for _, token := range service.Ports {
			if portMatches(token, requiredPort) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func portMatches(token string, requiredPort int) bool {
	clean := strings.TrimSpace(token)
	if clean == "" {
		return false
	}
	if strings.Contains(clean, "-") {
		parts := strings.SplitN(clean, "-", 2)
		if len(parts) != 2 {
			return false
		}
		start, errStart := strconv.Atoi(strings.TrimSpace(parts[0]))
		end, errEnd := strconv.Atoi(strings.TrimSpace(parts[1]))
		if errStart != nil || errEnd != nil {
			return false
		}
		if start > end {
			start, end = end, start
		}
		return requiredPort >= start && requiredPort <= end
	}
	value, err := strconv.Atoi(clean)
	if err != nil {
		return false
	}
	return value == requiredPort
}

func networkExprOverlapsPrefix(expr string, required netip.Prefix) bool {
	clean := strings.TrimSpace(expr)
	if clean == "" {
		return false
	}
	if strings.Contains(clean, "/") {
		pfx, err := netip.ParsePrefix(clean)
		if err != nil {
			return false
		}
		pfx = pfx.Masked()
		return pfx.Contains(required.Addr()) || required.Contains(pfx.Addr())
	}
	if strings.Contains(clean, "-") {
		parts := strings.SplitN(clean, "-", 2)
		if len(parts) != 2 {
			return false
		}
		start, errStart := netip.ParseAddr(strings.TrimSpace(parts[0]))
		end, errEnd := netip.ParseAddr(strings.TrimSpace(parts[1]))
		if errStart != nil || errEnd != nil || start.Is4() != end.Is4() {
			return false
		}
		if start.Compare(end) > 0 {
			start, end = end, start
		}
		requiredStart := required.Masked().Addr()
		if !requiredStart.IsValid() || requiredStart.Is4() != start.Is4() {
			return false
		}
		return addrInRange(requiredStart, start, end) || required.Contains(start) || required.Contains(end)
	}
	addr, err := netip.ParseAddr(clean)
	if err != nil {
		return false
	}
	return required.Contains(addr)
}

func addrInRange(addr, start, end netip.Addr) bool {
	if addr.Compare(start) < 0 {
		return false
	}
	return addr.Compare(end) <= 0
}

func issue(code, message, severity, field string) shared.ValidationIssue {
	return shared.ValidationIssue{
		Code:     code,
		Message:  message,
		Severity: severity,
		Field:    field,
	}
}
