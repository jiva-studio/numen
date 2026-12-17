Feature: Search on the phone

  A search on the phone finds a note by its title or by its text, in the list of notes and on the plex.
  The notes found by their title come first.

  As a person who uses Numen on a phone
  I want to find a note by the words I wrote in it
  So that I can find a note whose title I do not remember

  Rule: A search finds a note by its title and by its text

    Scenario: A note is found by a word of its text
      Given the phone has the note "Cooking" with the text "salt"
      And the phone has the note "Bread" with the text "flour"
      When Numen opens on the phone
      And the person searches the notes on the phone for "flour"
      Then the phone lists the note "Bread" once

    Scenario: The notes found by their title come first
      Given the phone has the note "Cooking" with the text "salt"
      And the phone has the note "Salt" with the text "sea and rock"
      When Numen opens on the phone
      And the person searches the notes on the phone for "salt"
      Then the phone lists the note "Salt" before the note "Cooking"

  Rule: A note that sync brings is found by its text

    Scenario: A synced note is found by its text
      Given the empty vault "Test"
      And a sync server runs
      And the person creates an identity
      And the application "editor" starts
      And the person syncs the vault "Test"
      And the phone is connected to the synced vault "Test"
      And Numen is open on the phone
      When the person writes the note "Soup" with the text "water" in the vault "Test"
      And the person searches the notes on the phone for "water"
      Then the phone lists the note "Soup" once
