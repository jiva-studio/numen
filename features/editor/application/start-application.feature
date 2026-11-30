Feature: Start the application
  A person installs the application from the latest nightly release and starts it, and its window shows on the screen of the computer.

  As a person who keeps notes
  I want the installed application to open its window when I start it
  So that I can begin to work on my notes

  @live @os
  Scenario: The installed application shows its window
    Given the latest nightly release of Numen is installed
    When the person starts the installed application
    Then the installed application shows its window
