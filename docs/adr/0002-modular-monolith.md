# ADR-0002: Modular Monolith Backend

- Status: Accepted
- Decision: Begin with a modular monolith and explicit domain boundaries.
- Context: Microservices would add operational complexity before scale requirements are known.
- Consequences: Enforce module ownership and interfaces; extract services only with measured justification.
