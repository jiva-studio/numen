Feature: Start the application
  A person starts the installed application and sees its window on the screen of the computer.

  As a person who keeps notes
  I want the application to open its window when I start it
  So that I can begin to work on my notes

  @os
  Scenario: The application shows its window
    Given the empty vault "Test"
    When the application "editor" starts
    Then the title bar shows the vault "Test"
