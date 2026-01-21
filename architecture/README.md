# Architecture Documentation

This directory contains the core architectural specifications for the NetControl project.

## Documents

- **[JSON Payload Contract](./json-payload-contract.md)** - Defines the structure of configuration data exchanged between Control Plane and Agent
- **[REST API Specification](./rest-api-specification.md)** - Complete API endpoint definitions
- **[Agent State Machine](./agent-state-machine.md)** - Agent behavior and state transitions
- **[Handshake & Security](./handshake-security.md)** - Authentication and secure communication protocol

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
