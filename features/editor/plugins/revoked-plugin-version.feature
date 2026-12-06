Feature: Revoked plugin version
  Numen does not run a plugin version that the plugin registry revokes.

  As a person who uses plugins
  I want Numen to turn off a plugin version that the registry marks as harmful
  So that the plugin cannot reach my vault

  Background:
    Given the empty vault "Test"

  Scenario: A revoked plugin is off and shows why
    Given the plugin registry revokes "PDF Reader" version "any" for "Sends books to a server"
    When the application "editor" starts
    Then the plugin "PDF Reader" is revoked because "Sends books to a server"
    And the plugin "PDF Reader" is disabled

  Scenario: A plugin stays on when another version is revoked
    Given the plugin registry revokes "PDF Reader" version "0.0.1" for "Sends books to a server"
    When the application "editor" starts
    Then the plugin "PDF Reader" is enabled
