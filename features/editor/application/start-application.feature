Feature: Start the application
  A person installs the application from its installer and starts it, and its window shows on the screen of the computer.

  As a person who keeps notes
  I want the installed application to open its window when I start it
  So that I can begin to work on my notes

  @live @os
  Scenario: The installed application shows its window
    Given Numen is installed from its installer
    When the person starts the installed application
    Then the installed application shows its window
