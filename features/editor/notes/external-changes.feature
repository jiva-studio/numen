Feature: External changes of a note
  Another program changes the file of a note that is open.

  As a person who keeps notes
  I want my text to stay in a note that another program changes or removes
  So that I lose neither my text nor the other version

  Background:
    Given the empty vault "Test"
    And the vault has the following:
      | path             | text |
      | Shopping list.md | tea  |
    And the application "editor" starts

  Rule: A note follows its file

    Background:
      Given the person opens the note titled "Shopping list"

    Scenario: A note shows the text written last
      When another program writes "milk" in the note titled "Shopping list"
      And another program writes "eggs" in the note titled "Shopping list"
      Then the note titled "Shopping list" has "eggs"

    Scenario: A removed file keeps its text
      When another program removes the note titled "Shopping list" from disk
      Then the note titled "Shopping list" has "the note was removed from the vault"
      And the note titled "Shopping list" has "tea"

    Scenario: The note is recreated
      Given another program removes the note titled "Shopping list" from disk
      When the person chooses "Recreate it" for the note titled "Shopping list"
      Then the note titled "Shopping list" on disk has "tea"

  Rule: The text of the person stays, a conflict copy has the other version

    Background:
      Given the person opens the note titled "Shopping list"
      And the person writes "bread" in the note titled "Shopping list"

    Scenario: The text of the person stays in the note
      When another program writes "milk" in the note titled "Shopping list"
      Then the note titled "Shopping list" has "bread"
      And the note titled "Shopping list" on disk has "bread"

    Scenario: The other version is kept in a conflict copy
      When another program writes "milk" in the note titled "Shopping list"
      Then the vault "Test" has a conflict copy of the note "Shopping list" with the text "milk"

    Scenario: The same text makes no conflict copy
      When another program writes "bread" in the note titled "Shopping list"
      Then the vault "Test" has no conflict copy of the note "Shopping list"
