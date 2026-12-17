Feature: Notes and the plex on the phone

  The phone shows the notes of the vault in one list and the plex of the open note.
  Both show a note that sync brings while Numen is open.
  A search finds a note by its title or by its text.

  As a person who uses Numen on a phone
  I want to find a note in a list or in the plex
  So that I can read and write my notes on the phone

  Rule: The phone lists each note of the vault once

    Scenario: The note the vault opens with is listed once
      Given the phone has the note "Cooking" with the text "salt"
      And the phone has the note "Bread" with the text "flour"
      And the vault of the phone opens with the note "Cooking"
      When Numen opens on the phone
      Then the phone lists the note "Cooking" once
      And the phone lists the note "Bread" once

    Scenario: A note opened from the list keeps what the person writes
      Given the phone has the note "Cooking" with the text "salt"
      And Numen is open on the phone
      When the person opens the note "Cooking" from the list on the phone
      And the person writes the note "Cooking" with the text "pepper" on the phone
      Then the phone has the note "Cooking" with the text "pepper"

  Rule: The plex of the phone shows the open note and the notes related to it

    Background:
      Given the phone has the note "Cooking" with the text "salt"
      And the phone has the note "Bread" with the text "flour"
      And the note "Bread" is a "child" of the note "Cooking" on the phone
      And Numen is open on the phone

    Scenario: The plex shows the open note and its child
      When the person opens the note "Cooking" from the list on the phone
      Then the plex on the phone shows the focus note titled "Cooking"
      And the plex on the phone shows the child note titled "Bread"

    Scenario: A note opens from the plex
      Given the person opens the note "Cooking" from the list on the phone
      When the person opens the note "Bread" from the plex on the phone
      Then the phone shows the note "Bread"

  Rule: A search finds a note by its title and by its text, the notes found by title first

    Scenario: A note is found by a word of its text
      Given the phone has the note "Cooking" with the text "salt"
      And the phone has the note "Bread" with the text "flour"
      When Numen opens on the phone
      And the person searches the notes on the phone for "flour"
      Then the phone lists the note "Bread" once

    Scenario: The notes found by their title come before the notes found by their text
      Given the phone has the note "Cooking" with the text "salt"
      And the phone has the note "Salt" with the text "sea and rock"
      When Numen opens on the phone
      And the person searches the notes on the phone for "salt"
      Then the phone lists the note "Salt" before the note "Cooking"

  Rule: A note that sync brings shows without a restart

    Background:
      Given the empty vault "Test"
      And a sync server runs
      And the person creates an identity
      And the application "editor" starts
      And the person writes the note "Cooking" with the text "salt" in the vault "Test"
      And the person syncs the vault "Test"
      And the phone is connected to the synced vault "Test"
      And Numen is open on the phone

    Scenario: A synced note shows in the list
      When the person writes the note "Soup" with the text "water" in the vault "Test"
      Then the phone lists the note "Soup" once

    Scenario: A synced note shows in the plex
      Given the person opens the note "Cooking" from the list on the phone
      When the person writes the note "Soup" as a "child" of the note "Cooking" in the vault "Test"
      Then the plex on the phone shows the child note titled "Soup"

    Scenario: A synced note is found by its text
      When the person writes the note "Soup" with the text "water" in the vault "Test"
      And the person searches the notes on the phone for "water"
      Then the phone lists the note "Soup" once
