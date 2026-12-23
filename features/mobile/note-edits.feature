Feature: Keep the edits of a note on the phone

  As a person who writes notes on a phone
  I want the text I typed to stay in the note
  So that I lose nothing when I leave the note or when the note changes elsewhere

  Background:
    Given the phone has the note "Shopping list" with the text "milk"
    And the phone has the note "Cooking" with the text "salt"
    And Numen is open on the phone
    And the person opens the note "Shopping list" from the list on the phone

  Rule: Leaving a note saves its edits

    Scenario: The person goes back
      Given the person types "milk, eggs" in the note "Shopping list" on the phone
      When the person goes back
      Then the note "Shopping list" on the phone has the text "milk, eggs"

    Scenario: The person opens another note
      Given the person types "milk, eggs" in the note "Shopping list" on the phone
      When the person opens the note "Cooking" on the phone
      Then the note "Shopping list" on the phone has the text "milk, eggs"

    Scenario: The person opens another app
      Given the person types "milk, eggs" in the note "Shopping list" on the phone
      When the person opens another app on the phone
      Then the note "Shopping list" on the phone has the text "milk, eggs"

    Scenario: A text that cannot be saved stays open
      Given the person types a text that cannot be saved in the note "Shopping list" on the phone
      When the person goes back
      Then the note "Shopping list" is open on the phone with the typed text
      And the phone says why the note is not saved

  Rule: A change from elsewhere and the edits are both kept

    Scenario: Another line changes elsewhere
      Given the person types "milk, eggs" in the note "Shopping list" on the phone
      When the line "bread" is added to the note "Shopping list" on another device
      Then the phone shows the text "milk, eggs" in the note "Shopping list"
      And the phone shows the text "bread" in the note "Shopping list"

    Scenario: The same line changes elsewhere
      Given the person types "milk, eggs" in the note "Shopping list" on the phone
      When the text "milk" of the note "Shopping list" is changed to "oat milk" on another device
      Then the phone shows the text "milk, eggs" in the note "Shopping list"
      And the phone shows the text "oat milk" in the note "Shopping list"

    Scenario: The note is removed elsewhere
      Given the person types "milk, eggs" in the note "Shopping list" on the phone
      And the note "Shopping list" is removed on another device
      When the person goes back
      Then the note "Shopping list" on the phone has the text "milk, eggs"
