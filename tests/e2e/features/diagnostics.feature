@e2e @diagnostics
Feature: Operate Backend Lab and URL performance diagnostics
  As a backend developer
  I want MCP inspection, local webhook catching and replay, safe AI debug redaction, and offline auth/crypto tools in one workspace
  So that modern API and AI-era backend integrations can be verified locally

  Background:
    Given Validex is running with a deterministic native bridge
    And I am in the "Diagnostics" workspace

  @mcp @happy-path
  Scenario: Connect to an MCP server, inspect tools, and execute a tool call
    When I open the "MCP" diagnostics mode
    And I connect and inspect the MCP server
    Then the MCP inspector lists the discovered tools and form schema
    When I execute the selected MCP tool
    Then the MCP call result and JSON-RPC wire transcript are shown
    And the diagnostics workspace has no uncaught frontend error

  @webhook @happy-path
  Scenario: Capture a sample webhook, verify HMAC signature, and replay double delivery
    When I open the "Webhook" diagnostics mode
    And I start the local webhook catcher and send a sample Stripe webhook
    Then the captured webhook appears in the inbox with its headers and payload
    When I verify the webhook HMAC signature and run a double-delivery replay
    Then the HMAC verification passes and two consistent replay attempts are reported
    And the diagnostics workspace has no uncaught frontend error

  @safe-ai @security @happy-path
  Scenario: Redact secrets locally into an AI-safe Markdown debug bundle
    When I open the "Safe AI" diagnostics mode
    And I redact a secret-bearing trace in Safe AI Debug Export
    Then the Safe AI output masks tokens and secrets in Markdown
    And the diagnostics workspace has no uncaught frontend error

  @jwt @security
  Scenario: Decode a JWT offline and verify its signature with PEM
    When I open the "JWT" diagnostics mode
    And I provide the "JWT verification inputs" diagnostics fixture
    When I run the "verify JWT" diagnostics operation
    Then the diagnostics result shows the "verified JWT signature" summary
    And the diagnostics workspace has no uncaught frontend error

  @crypto @happy-path
  Scenario: Compute an offline HMAC digest and inspect developer utilities
    When I open the "Crypto" diagnostics mode
    And I compute an offline HMAC-SHA256 digest
    Then the crypto output and UUID/ULID/Cron utilities are visible
    And the diagnostics workspace has no uncaught frontend error

  @performance @happy-path
  Scenario Outline: Run a detailed URL benchmark in its own workspace
    Given the viewport is "<viewport>"
    And I am in the "Performance" workspace
    And I provide the "URL performance target" diagnostics fixture
    When I run the "test URL performance" diagnostics operation
    Then the diagnostics result shows the "URL timing samples" summary
    And a successful diagnostics status is announced
    And no application content overflows the viewport horizontally
    And performance result tables expose labeled cells without hidden horizontal content
    And the diagnostics workspace has no uncaught frontend error

    Examples:
      | viewport |
      | 1440x900 |
      | 390x844  |

  @performance @error
  Scenario: Keep failed samples in the aggregate and continue the benchmark
    Given I am in the "Performance" workspace
    And Diagnostics uses the "English" locale
    And the URL benchmark has one failed and one successful sample
    When I run the "test URL performance" diagnostics operation
    Then the URL benchmark reports both samples and a fifty percent error rate
    And the diagnostics workspace has no uncaught frontend error

  @performance @cancellation @error @i18n
  Scenario Outline: Retry URL performance cancellation when the backend rejects Stop
    Given Diagnostics uses the "<locale>" locale
    And a URL performance sample is still in progress
    And the backend rejects the first performance Stop command
    When I stop the URL performance test
    Then the URL performance test stays busy with a localized actionable Stop error
    And Stop can be retried for the same active URL performance operation
    When I retry stopping the URL performance test
    Then the URL performance test becomes idle and announces cancellation
    And both Stop commands used the active URL performance operation identifier
    And the diagnostics workspace has no uncaught frontend error

    Examples:
      | locale  |
      | English |
      | Türkçe  |
