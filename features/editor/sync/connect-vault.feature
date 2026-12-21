@stand
Feature: Connect a vault to Numen Sync

  A person connects a vault to their identity as a new synced vault, or to a synced vault that exists.

  As a person who uses Numen on more than one computer
  I want to choose which vault a folder syncs with
  So that the same notes are on every computer

  Background:
    Given the empty vault "Test"
    And a sync server that sells subscriptions runs
    And the person has an identity
    And the application "editor" starts
    And the person buys the plan "Basic"

  Rule: A vault is connected as a new synced vault or to an existing one

    Scenario: A new synced vault is listed
      When the person syncs the vault "Test"
      Then the sync settings list the synced vault "Test"

    Scenario: A second computer lists the synced vaults of the identity
      Given the person syncs the vault "Test"
      When a second computer restores the identity from the recovery words
      Then the second computer can connect to the synced vault "Test"

    Scenario: A folder joins an existing synced vault
      Given the person syncs the vault "Test"
      And a second computer restores the identity from the recovery words
      When the second computer connects its vault "Copy" to the synced vault "Test"
      Then the sync settings of the second computer show the vault "Copy" as synced

    Scenario: A renamed vault stays connected
      Given the person syncs the vault "Test"
      When the person renames the vault "Test" to "Work"
      Then the sync settings list the synced vault "Work"

  Rule: The title bar offers to sync the open vault that does not sync

    Scenario: The title bar shows that the open vault does not sync
      Given the person opens the sync settings
      Then the title bar offers to sync the vault "Test"

    Scenario: A vault syncs from the title bar
      Given the person opens the sync settings
      And the title bar lists the vault "Test" as "Click to start syncing"
      When the person syncs the vault "Test" from the title bar
      Then the title bar lists the vault "Test" as synced
      And the sync settings list the synced vault "Test"

  Rule: A copy of a connected vault is not added twice

    Scenario: A copy of a connected folder is refused
      Given the person syncs the vault "Test"
      And the sync settings list the synced vault "Test"
      When the person adds a copy of the vault "Test" as the vault "Copy"
      Then the window shows the message "folder is a copy of a vault already added"

  Rule: Numen Sync needs an identity to connect

    Scenario: A vault is not connected without an identity
      Given the person deletes the identity from this device
      When the person opens the sync settings
      Then the vault "Test" is not synced
      And the title bar does not offer to sync the vault "Test"
