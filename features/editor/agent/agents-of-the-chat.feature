Feature: Agents of the chat
  The chat answers through the agents a person chooses on the page of Agent Chat. An agent program
  installed on this computer is found and listed with no setup.

  As a person who uses the agent
  I want the agents installed on my computer to be ready in the chat
  So that I can ask them without setting them up

  Scenario: An agent found on this computer is listed as a connection
    Given the empty vault "Test"
    And the program "Claude Code" is installed on this computer
    And the application "editor" starts
    And the person enables the plugin "Claude Code Agent"
    Then the connections list has the following connections:
      | name        | type        |
      | Claude Code | Claude Code |
    And the connection "Claude Code" shows "Discovered"
    And the connection "Claude Code" cannot be opened

  Scenario: The models of an agent found on this computer are offered in the chat
    Given the empty vault "Test"
    And the program "Claude Code" is installed on this computer
    And the application "editor" starts
    And the person enables the plugin "Claude Code Agent"
    And the person sets the setting "Agents" of the plugin "Agent Chat" to the following rows:
      | connection  |
      | Claude Code |
    When the person runs the command "Open agent chat"
    Then the agent offers the following models:
      | agent       | model |
      | Claude Code | Opus  |
      | Claude Code | Haiku |

  Scenario: The models of an agent are offered at once after the application is updated
    Given the empty vault "Test"
    And the program "Claude Code" is installed on this computer
    And the application "editor" starts
    And the person enables the plugin "Claude Code Agent"
    And the person sets the setting "Agents" of the plugin "Agent Chat" to the following rows:
      | connection  |
      | Claude Code |
    And the person runs the command "Open agent chat"
    And the agent offers the following models:
      | agent       | model |
      | Claude Code | Opus  |
      | Claude Code | Haiku |
    And the program "Claude Code" does not answer
    When the application "editor" is updated
    Then the agent offers the following models:
      | agent       | model |
      | Claude Code | Opus  |
      | Claude Code | Haiku |
