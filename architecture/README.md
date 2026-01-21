# Architecture Documentation

This directory contains the core architectural specifications for the NetControl project.

## Documents

### Core Specifications

- **[JSON Payload Contract](./json-payload-contract.md)** - Defines the structure of configuration data exchanged between Control Plane and Agent
- **[REST API Specification](./rest-api-specification.md)** - Complete API endpoint definitions
- **[Agent State Machine](./agent-state-machine.md)** - Agent behavior and state transitions
- **[Handshake & Security](./handshake-security.md)** - Authentication and secure communication protocol

### Feature Documentation

- **[FQDN Resolution](./fqdn-resolution.md)** - Dynamic DNS resolution and nftables set updates
- **[Data Model](./data-model.md)** - Database schema and data structures
- **[Policy Confirmation and Rollback](./policy-confirmation-rollback.md)** - Optional confirmation mechanism with automatic rollback
- **[Policy Diff and Change Tracking](./policy-diff-tracking.md)** - Change visualization and diff generation

### Operational Documentation

- **[Error Handling](./error-handling.md)** - Error codes, recovery procedures, and troubleshooting
- **[Configuration Reference](./configuration-reference.md)** - Technical reference for all configuration options
- **[Agent Configuration Management](./agent-configuration-management.md)** - How admins create and manage agent configuration files
- **[Deployment Guide](./deployment.md)** - Deployment instructions for Control Plane and Agents

### Planning

- **[MVP Scope](./mvp-scope.md)** - Minimum Viable Product definition, what's in v1.0 and what's deferred
- **[Future Features and Ideas](./future-features.md)** - Roadmap, potential enhancements, and ideas for future development

## Overview

NetControl is a distributed firewall management system that provides centralized control of nftables policies across Linux infrastructure.

### Key Components

- **Control Plane**: SaaS backend (Go) managing policies, objects, and multi-tenant isolation
- **Edge Agent**: Lightweight binary (Go) installed on client infrastructure, pulls and applies configurations
- **Communication**: Outbound HTTPS (port 443) from agent to Control Plane

### Architecture Principles

- **Pull-based**: Agents initiate all communication (no inbound ports required)
- **Multi-tenant**: Complete data isolation per organization
- **Group-based**: Policies are applied to agent groups, not individual nodes
- **Stateless agents**: Agents don't store sensitive data long-term
