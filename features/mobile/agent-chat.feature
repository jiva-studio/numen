Feature: Changes of the agent on the phone

  The agent can write, move and delete notes. Its reply names the notes it changed, and the person can undo them.

  As a person who asks the agent on a phone
  I want to see which notes a reply changed
  So that I can read them or undo the changes

  Rule: A reply names each note it changed

    Scenario: A note changed twice is named once
      Given the phone has the note "Cooking" with the text "salt"
      And the phone has the note "Bread" with the text "flour"
      When the agent on the phone writes the notes "Cooking", "Bread" and "Cooking"
      Then the reply on the phone names the changed notes "Cooking" and "Bread"

    Scenario: A deleted note is named before the changed notes
      Given the phone has the note "Cooking" with the text "salt"
      And the phone has the note "Bread" with the text "flour"
      When the agent on the phone writes the note "Cooking" and deletes the note "Bread"
      Then the reply on the phone names the deleted note "Bread" before the changed note "Cooking"

    Scenario: A changed note opens from the reply
      Given the phone has the note "Cooking" with the text "salt"
      And the agent on the phone renames the note "Cooking" to "Soup"
      When the person opens the note "Soup" from the reply on the phone
      Then the phone shows the note "Soup"

    Scenario: A reply that stops early names what it changed
      Given the phone has the note "Cooking" with the text "salt"
      And the agent on the phone writes the note "Cooking"
      When the agent on the phone stops before the end of its reply
      Then the reply on the phone names the changed note "Cooking"
      And the person can undo the reply on the phone

  Rule: The person can undo what a reply changed

    Scenario: Undo gives every note its text before the reply
      Given the phone has the note "Cooking" with the text "salt"
      And the agent on the phone writes the note "Cooking" with the text "pepper"
      When the person undoes the reply on the phone
      Then the phone has the note "Cooking" with the text "salt"
      And the reply on the phone says that the note "Cooking" is undone

    Scenario: A reply that changed nothing has nothing to undo
      Given the phone has the note "Cooking" with the text "salt"
      When the agent on the phone answers and changes no note
      Then the person cannot undo the reply on the phone
