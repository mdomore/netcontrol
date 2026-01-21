# Future Features and Ideas

This document tracks potential future enhancements, ideas, and roadmap items for NetControl. These features are not currently implemented but represent possible directions for the project.

## eBPF Integration

### Overview

Extend NetControl to support eBPF (extended Berkeley Packet Filter) as an alternative or complement to nftables for high-performance packet filtering. eBPF allows filtering packets at the kernel level before they reach the network stack, providing superior performance for high-throughput scenarios.

### Motivation

- **Performance**: eBPF/XDP can process packets at line rate (millions of packets per second)
- **Low Latency**: Packet filtering happens before kernel network stack processing
- **DDoS Protection**: Ideal for mitigating large-scale attacks
- **Cloud Integration**: Many cloud providers use eBPF-based networking (e.g., Cilium in Kubernetes)

### Architecture

#### Provider Pattern

Extend the existing provider pattern to support eBPF:

```go
type FirewallProvider interface {
    ApplyPolicy(policy Policy) error
    FlushRules() error
    GetStatus() (Status, error)
}

// Existing
type NftablesProvider struct { ... }

// New
type EBPFProvider struct { ... }
```

#### eBPF Program Structure

eBPF programs would be compiled from policy rules:

1. **Policy → eBPF Source**: Convert NetControl policy to eBPF C code
2. **Compilation**: Use `clang` to compile to eBPF bytecode
3. **Loading**: Load bytecode into kernel via `bpf()` syscall
4. **Attaching**: Attach to network interface (XDP, TC, or socket)

#### XDP (Express Data Path) Integration

For maximum performance, use XDP hook point:

- **Hook Point**: Before kernel network stack
- **Performance**: Can handle 10M+ packets/second
- **Use Cases**: DDoS mitigation, high-performance filtering
- **Limitations**: Only supports drop/allow (no NAT, no connection tracking)

#### TC (Traffic Control) Integration

For more advanced features:

- **Hook Point**: After kernel network stack
- **Features**: Supports NAT, connection tracking, more complex rules
- **Performance**: Lower than XDP but still very high
- **Use Cases**: General-purpose high-performance filtering

### Implementation Considerations

#### Compilation Pipeline

```
NetControl Policy (JSON)
    ↓
Policy Parser
    ↓
eBPF Code Generator
    ↓
Clang Compiler
    ↓
eBPF Bytecode
    ↓
Kernel Loader
    ↓
Attached to Interface
```

#### Rule Translation

Map NetControl rules to eBPF:

- **Network Objects** → eBPF maps (BPF_MAP_TYPE_HASH)
- **Service Objects** → Port matching in eBPF program
- **Rules** → eBPF program logic (if/else chains)
- **FQDN Objects** → eBPF maps updated by userspace agent

#### Userspace Component

eBPF programs need userspace components for:

- **Map Updates**: Update IP addresses for FQDN objects
- **Statistics**: Read packet counters from eBPF maps
- **Dynamic Rules**: Hot-reload eBPF programs when rules change
- **Monitoring**: Export metrics from eBPF programs

### Challenges

1. **Complexity**: eBPF programming is more complex than nftables
2. **Kernel Requirements**: Requires Linux 4.8+ with eBPF support
3. **Compilation**: Need clang/LLVM toolchain on agent systems
4. **Debugging**: Harder to debug than nftables rules
5. **Portability**: eBPF programs are kernel-version specific

### Hybrid Approach

Support both nftables and eBPF:

- **Default**: Use nftables for compatibility
- **High-Performance Mode**: Use eBPF for high-throughput scenarios
- **Automatic Selection**: Agent chooses based on workload or configuration
- **Fallback**: If eBPF fails, fall back to nftables

### Use Cases

1. **DDoS Mitigation**: High-rate packet filtering
2. **Cloud Workloads**: Integration with Kubernetes/Cilium
3. **High-Performance Services**: CDN, load balancers
4. **Network Function Virtualization (NFV)**: Service provider use cases

### Configuration

```yaml
# Agent configuration
firewall:
  provider: "ebpf"  # "nftables" or "ebpf"
  ebpf:
    mode: "xdp"  # "xdp" or "tc"
    interface: "eth0"
    compile_on_agent: false  # Pre-compile on Control Plane
    program_path: "/var/lib/netcontrol/ebpf/filter.o"
```

### API Extensions

```json
{
  "policy_id": "pol-abc123",
  "provider": "ebpf",
  "ebpf_config": {
    "mode": "xdp",
    "optimization_level": "aggressive"
  },
  "rules": [ ... ]
}
```

### Performance Targets

- **Throughput**: 10M+ packets/second per core
- **Latency**: < 1 microsecond per packet
- **CPU Usage**: < 5% for 1M packets/second

### Dependencies

- Linux kernel 4.8+ (XDP) or 4.1+ (TC)
- LLVM/clang for compilation
- libbpf for program loading
- BCC or bpftool for debugging

### References

- [eBPF Documentation](https://ebpf.io/)
- [XDP Tutorial](https://github.com/xdp-project/xdp-tutorial)
- [Cilium eBPF](https://cilium.io/)
- [Linux eBPF](https://www.kernel.org/doc/html/latest/bpf/)

---

## Visual Rules Explorer Editor

### Overview

A visual explorer editor for rules that displays firewall rules as interactive diagrams. This feature would provide a graphical representation of network policies, making it easier to understand complex rule relationships and dependencies.

### Features

#### Diagram Visualization

- **Rule Diagrams**: Display rules as diagrams with groups representing:
  - **Source**: Source network objects, hosts, or FQDNs
  - **Destination**: Destination network objects, hosts, or FQDNs
  - **Ports**: Service objects and port ranges
  - **Links**: Visual connections between source, destination, and ports showing rule relationships

#### Resource Expansion

- **Expandable Resources**: Each resource (host, network object, FQDN, etc.) can be expanded to reveal underlying resources
- **Hierarchical View**: Navigate through nested resource structures (e.g., expand a network object to see individual hosts)

#### Host-Centric View

- **Host Selection**: Select a specific host to view all attached rules
- **Rule Display**: All rules affecting the selected host are displayed in a unified view
- **Alternative Perspectives**: View rules from different angles (by host, by network, by service)

### Use Cases

- **Rule Auditing**: Visually verify rule relationships and identify potential conflicts
- **Policy Understanding**: Quickly understand complex policy structures
- **Troubleshooting**: Identify which rules affect a specific host or service
- **Documentation**: Generate visual documentation of network policies

### Implementation Notes

- This is a long-term future feature
- Would likely require a web-based UI component
- Could integrate with existing REST API for rule data
- May use graph visualization libraries (e.g., D3.js, Cytoscape.js, or similar)

---

## Additional Future Features

_More ideas will be added here as they are identified._
