Feature: Ask the agent about the open note on the phone

  The agent knows the note, the recording or the plex the person sees when the person sends a message.
  A request that names no note is about the open note.

  As a person who asks the agent on a phone
  I want to ask for a change of the open note without its name
  So that the agent changes the note I see

  Rule: A message carries what the phone shows

    Background:
      Given the phone has the note "Shopping list" with the text "milk"
      And the phone has the note "Cooking" with the text "salt"
      And the phone has the recording "Talk"
      And Numen is open on the phone

    Scenario: The agent knows the open note
      Given the person opens the note "Shopping list" from the list on the phone
      When the person sends the message "Add bread" to the agent on the phone
      Then the agent is told that the note "Shopping list" is open

    Scenario: The agent knows the open recording
      Given the person opens the recording "Talk" from the list on the phone
      When the person sends the message "Make a summary" to the agent on the phone
      Then the agent is told that the recording "Talk" is open

    Scenario: The agent knows the note in the center of the plex
      Given the plex on the phone shows the focus note titled "Cooking"
      When the person sends the message "Add pepper" to the agent on the phone
      Then the agent is told that the plex shows the note "Cooking"

    Scenario: The agent knows the new name of a renamed note
      Given the person opens the note "Shopping list" from the list on the phone
      And the note "Shopping list" is renamed to "Food"
      When the person sends the message "Add bread" to the agent on the phone
      Then the agent is told that the note "Food" is open

    Scenario Outline: The agent is told about no note from a list
      Given the phone shows the list of <items>
      When the person sends the message "Add bread" to the agent on the phone
      Then the agent is told about no open note

      Examples:
        | items |
        | notes |
        | chats |

  Rule: A chat opened from an answer keeps the note the person came from

    Background:
      Given the phone has the note "Shopping list" with the text "milk"
      And Numen is open on the phone
      And the person opens the note "Shopping list" from the list on the phone
      And the person sends the message "Add bread" to the agent on the phone
      And the person opens the chat from the answer on the phone

    Scenario: The next message in the chat is about the note
      When the person sends the message "Add eggs" to the agent on the phone
      Then the agent is told that the person came from the note "Shopping list"

    Scenario: The chat opened from the list of chats is about no note
      Given the person goes back
      And the person opens the chat "Add bread" from the list on the phone
      When the person sends the message "Add eggs" to the agent on the phone
      Then the agent is told about no open note

  Rule: The open note keeps the text of the person and of the agent

    Scenario: The agent adds to a text that is not saved yet
      Given the phone has the note "Shopping list" with the text "milk"
      And Numen is open on the phone
      And the person opens the note "Shopping list" from the list on the phone
      And the person types "milk, eggs" in the note "Shopping list" on the phone
      When the agent adds "bread" to the note "Shopping list"
      Then the phone shows the text "eggs" in the note "Shopping list"
      And the phone shows the text "bread" in the note "Shopping list"
