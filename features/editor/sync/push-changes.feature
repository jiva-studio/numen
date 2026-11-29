Feature: Receive changes within seconds

  The server tells the receiving computer about the note as soon as it stores the change.

  As a person who uses Numen on more than one computer
  I want a note I write on one computer to reach the other in seconds
  So that I see my work on both computers without waiting

  Background:
    Given the person has the synced vault "Test" on two computers
    And the second computer waits for the server to tell it about changes

  Rule: A change reaches the other computer within seconds

    @stand
    Scenario: A new note appears on the second computer
      When the person writes the note "Shopping list" with the text "milk" in the vault "Test"
      Then the second computer receives "Shopping list" with text "milk" within 5 seconds of the server storing it

  Rule: A computer receives changes again after its connection drops

    @stand
    Scenario: A note written after the connection drops still arrives
      Given the second computer goes offline for a moment
      When the person writes the note "Shopping list" with the text "milk" in the vault "Test"
      Then the second computer receives "Shopping list" with text "milk" within 15 seconds of the server storing it

  Rule: A computer receives changes again after the server was away

    @stand
    Scenario: A note written after the server runs again arrives
      Given the sync server stops
      And the sync server runs again
      When the person writes the note "Shopping list" with the text "milk" in the vault "Test"
      Then the second computer receives "Shopping list" with text "milk" within 15 seconds of the server storing it
