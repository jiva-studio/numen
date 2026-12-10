Feature: Code audit of a plugin
  Numen shows the code audit that the plugin registry publishes for a plugin.

  As a person who uses plugins
  I want to read the code audit of a plugin in Numen
  So that I know what the audit found before I trust the plugin

  Background:
    Given the empty vault "Test"

  Scenario: A plugin shows the code audit of its version
    Given the plugin registry audits "PDF Reader" version "installed" as "Passed" with "Reads books only."
    When the application "editor" starts
    Then the code audit of "PDF Reader" is "Passed" for version "installed" with "Reads books only."

  Scenario: A version without an audit shows the latest audit
    Given the plugin registry audits "PDF Reader" version "0.0.1" as "Warning" with "Writes a log file."
    When the application "editor" starts
    Then the code audit of "PDF Reader" says the version is not audited yet
    And the code audit of "PDF Reader" is "Warning" for version "0.0.1" with "Writes a log file."
