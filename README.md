# NetControl

A distributed firewall management system for Linux infrastructure, providing centralized control of nftables policies with a Fortigate/ASA-like object-based abstraction.

## Overview

NetControl enables network engineers to manage firewall rules across large Linux server fleets using a centralized Control Plane and lightweight Edge Agents. Policies are defined using network and service objects, then automatically applied to individual agents or agent groups. Objects can represent IP addresses, IP ranges, service ports, or port ranges. Agents can also use nftables sets to support FQDN-based filtering.

### Key Features

- **Object-Based Management**: Define IP groups and services once, reuse across rules
- **Group-Based Policies**: Apply policies to agent groups (e.g., "web-servers", "db-cluster")
- **Multi-Tenant**: Complete isolation between organizations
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
