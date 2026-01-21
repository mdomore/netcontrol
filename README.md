# NetControl

A distributed firewall management system for Linux infrastructure, providing centralized control of nftables policies with a Fortigate/ASA-like object-based abstraction.

## Overview

NetControl enables network engineers to manage firewall rules across large Linux server fleets using a centralized Control Plane and lightweight Edge Agents. Policies are defined using network and service objects, then automatically applied to individual agents or agent groups. Objects can represent IP addresses, IP ranges, service ports, or port ranges. Agents can also use nftables sets to support FQDN-based filtering.

NetControl is designed as a fully multi-tenant system: all objects, rules, agents, groups, and policies are strictly isolated per organization. Each tenant has its own logical namespace and data scope, ensuring that configurations and security policies cannot be shared or accessed across organizations.

For FQDN-based rules, agents periodically resolve the configured domain names and automatically update the underlying nftables sets when DNS entries change. These updates require no user action; each change is logged locally and reported back to the Control Plane for visibility and audit purposes.

### Key Features

- **Object-Based Management**: Define IP groups and services once, reuse across rules
- **Group-Based Policies**: Apply policies to agent groups (e.g., "web-servers", "db-cluster")
- **Multi-Tenant**: Complete isolation between organizations
- **Dynamic FQDN Handling**: Agents periodically re-resolve FQDNs and update nftables sets automatically, with full logging and reporting
- **Pull-Based Architecture**: Agents initiate all communication (zero inbound ports)
- **nftables Support**: Native support for modern Linux firewall

## Architecture

The system consists of two main components:

- **Control Plane**: SaaS backend (Go) managing policies, objects, and multi-tenant isolation
- **Edge Agent**: Lightweight binary (Go) installed on client infrastructure, pulls and applies configurations

See the [Architecture Documentation](./architecture/README.md) for detailed specifications.

## Documentation

All architectural specifications are located in the [`architecture/`](./architecture/) directory:

- **[JSON Payload Contract](./architecture/json-payload-contract.md)** - Configuration data structure
- **[REST API Specification](./architecture/rest-api-specification.md)** - Complete API endpoints
- **[Agent State Machine](./architecture/agent-state-machine.md)** - Agent behavior and lifecycle
- **[Handshake & Security](./architecture/handshake-security.md)** - Authentication and security protocol

## Project Status

🚧 **Early Development** - Architecture and specifications are being finalized. Implementation to follow.

## License

TBD
