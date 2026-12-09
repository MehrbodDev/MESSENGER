# Initial Threat Model

## Assets
- Account credentials and passkey material
- Device identity and session tokens
- Private conversation keys
- Encrypted message payloads and attachments
- Contact and conversation metadata
- Administrative credentials and deployment secrets

## Adversaries
- Network attacker
- Malicious or compromised client
- Compromised server operator
- Account takeover attacker
- Malicious dependency or build pipeline
- Abusive user or automated spammer

## Security objectives
- Confidentiality of supported E2EE content
- Integrity and authenticity of messages
- Account and device access control
- Minimize retained metadata
- Recoverability without server access to private keys
- Auditable and reproducible releases

## Out of scope for this initial model
- Anonymity against global traffic analysis
- Protection from a fully compromised endpoint
- Guaranteeing that a recipient cannot copy or disclose received content

This model must be reviewed and expanded before production use.
