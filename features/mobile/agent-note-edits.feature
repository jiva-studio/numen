Feature: Ask the agent for a change of a note that is not saved yet

  As a person who asks the agent on a phone
  I want the agent to work on the text I typed
  So that the open note keeps my text and the text of the agent

  Scenario: The agent adds to a text that is not saved yet
    Given the phone has the note "Shopping list" with the text "milk"
    And Numen is open on the phone
    And the person opens the note "Shopping list" from the list on the phone
    And the person types "milk, eggs" in the note "Shopping list" on the phone
    When the agent adds "bread" to the note "Shopping list"
    Then the phone shows the text "eggs" in the note "Shopping list"
    And the phone shows the text "bread" in the note "Shopping list"
