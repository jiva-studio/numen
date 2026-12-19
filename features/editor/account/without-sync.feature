@stand
Feature: Numen Account works without Numen Sync

  Numen Account signs in to the account server with the identity of this device when the person opens the plans or removes a device, also while Numen Sync is off.

  As a person who uses Numen without Numen Sync
  I want to choose a plan and remove a device without Numen Sync
  So that my subscription and my devices do not depend on syncing

  Background:
    Given the empty vault "Test"
    And a sync server runs
    And the person creates an identity
    And the application "editor" starts

  Rule: Numen Account signs in for the plans

    Scenario: Opening the plans signs in while Numen Sync is off
      Given the person disables the plugin "Numen Sync"
      When the person opens the plans
      Then this device is signed in to the account server

  Rule: A device is removed while Numen Sync is off

    Scenario: A device that never synced is removed while Numen Sync is off
      Given the second computer is linked to the identity of the person
      And the person disables the plugin "Numen Sync"
      When the person revokes the second computer
      Then the identity has 1 device
