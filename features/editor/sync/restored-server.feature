Feature: Numen Sync after the server is restored from a backup

  The operator can restore the sync server to an earlier backup. The computers keep their notes and send them again.

  As a person who uses Numen Sync
  I want my notes to stay as they are on my computers when the server loses its newest data
  So that a restore of the server never takes my work back

  Background:
    Given the empty vault "Test"
    And a sync server that sells subscriptions runs
    And the person has an identity
    And the application "editor" starts

  Rule: A restored server gets the notes of the computers back

    Background:
      Given the person buys the plan "Basic"
      And the person syncs the vault "Test"
      And a second computer restores the identity from the recovery words
      And the second computer connects its vault "Copy" to the synced vault "Test"

    @stand
    Scenario: A note written after the backup returns to the server
      Given the operator makes a backup of the sync server
      And the person writes the note "Shopping list" with the text "milk" in the vault "Test"
      And the second computer has the note "Shopping list" with the text "milk" in its vault "Copy"
      When the operator restores the sync server from the backup
      Then the synced vault "Test" holds the note "Shopping list" with the text "milk"

    @stand
    Scenario: A restored server does not bring back an old text
      Given the person writes the note "Shopping list" with the text "milk" in the vault "Test"
      And the second computer has the note "Shopping list" with the text "milk" in its vault "Copy"
      And the operator makes a backup of the sync server
      And the person writes the note "Shopping list" with the text "bread" in the vault "Test"
      And the second computer has the note "Shopping list" with the text "bread" in its vault "Copy"
      When the operator restores the sync server from the backup
      Then the vault "Test" has the note "Shopping list" with the text "bread"
      And the second computer has the note "Shopping list" with the text "bread" in its vault "Copy"
      And the synced vault "Test" holds the note "Shopping list" with the text "bread"

    @stand
    Scenario: A note removed after the backup stays removed
      Given the person writes the note "Shopping list" with the text "milk" in the vault "Test"
      And the second computer has the note "Shopping list" with the text "milk" in its vault "Copy"
      And the operator makes a backup of the sync server
      And the person removes the note "Shopping list" in the vault "Test"
      And the second computer does not have the file "Shopping list.md" in its vault "Copy"
      When the operator restores the sync server from the backup
      Then the synced vault "Test" does not hold the note "Shopping list"
      And the second computer does not have the file "Shopping list.md" in its vault "Copy"

    @stand
    Scenario: A computer that was away sends its note after the restore
      Given the operator makes a backup of the sync server
      And the second computer goes offline
      And the second computer writes the note "Shopping list" with the text "eggs" in its vault "Copy"
      And the operator restores the sync server from the backup
      When the second computer goes online
      Then the synced vault "Test" holds the note "Shopping list" with the text "eggs"

  Rule: The list of synced vaults comes back

    @stand
    Scenario: A vault connected after the backup is listed again
      Given the person buys the plan "Basic"
      And a second computer restores the identity from the recovery words
      And the empty vault "Work"
      And the operator makes a backup of the sync server
      And the person runs the command "Create vault" with:
        | Folder | Work |
      And the window has the vault "Work"
      And the person syncs the vault "Work"
      And the sync settings list the synced vault "Work"
      When the operator restores the sync server from the backup
      Then the second computer can connect to the synced vault "Work"

  Rule: The operator recovers subscriptions bought after the backup

    @stand
    Scenario: A subscription is active after the operator restores its purchase
      Given the person opens the page "Identity and licenses"
      And the page offers to buy the subscription
      And the operator makes a backup of the sync server
      And the person buys the plan "Basic"
      And the person opens the page "System"
      When the operator restores the sync server from the backup
      Then the page offers to buy the subscription
      When the person opens the page "System"
      And the operator binds the purchase to the restored account
      Then the subscription is active

  Rule: A restore the computers are not told of changes nothing on them

    @stand
    Scenario: A computer waits until it is told of the restore
      Given the person buys the plan "Basic"
      And the person syncs the vault "Test"
      And a second computer restores the identity from the recovery words
      And the second computer connects its vault "Copy" to the synced vault "Test"
      And the person writes the note "Shopping list" with the text "bread" in the vault "Test"
      And the second computer has the note "Shopping list" with the text "bread" in its vault "Copy"
      And the operator makes a backup of the sync server
      And the person writes the note "Shopping list" with the text "eggs" in the vault "Test"
      And the second computer has the note "Shopping list" with the text "eggs" in its vault "Copy"
      When the operator restores the sync server from the backup without telling the computers
      Then the person is told "The sync server went back to an earlier state"
      And the vault "Test" has the note "Shopping list" with the text "eggs"
