Feature: Numen Sync plan change

  A person moves an active subscription to a larger or a smaller plan, and is asked before the change is made.

  As a person who uses Numen Sync
  I want to change my plan when my notes grow or shrink
  So that I do not pay for space I do not use and do not change my plan by mistake

  Background:
    Given the empty vault "Test"
    And a sync server that sells the plans "Basic" with 10 GB, "Plus" with 100 GB and "Pro" with 250 GB runs
    And the person has an identity
    And the application "editor" starts
    And the person opens the page "Identity and licenses"
    And the person buys the plan "Basic"

  Rule: An active subscription changes its plan

    @stand
    Scenario: The subscription shows the smaller plan after the change
      Given the person changes the plan to "Pro"
      When the person changes the plan to "Plus"
      Then the subscription shows the plan "Plus" with 100 GB

    @stand
    Scenario: The plan that is bought is shown as current and is not offered
      When the person opens the page "Identity and licenses"
      Then the page offers to change the plan to "Plus"
      And the page shows the plan "Basic" as the current plan
      And the page does not offer to change the plan to "Basic"

    @stand
    Scenario: An ended subscription offers to buy, not to change
      Given the subscription ended 10 days ago
      When the person opens the page "Identity and licenses"
      Then the page offers to buy the plan "Plus" with 100 GB
      And plan changes are unavailable for the subscription

    @stand
    Scenario: The plans of a change mark none as recommended
      When the person opens the page "Identity and licenses"
      Then the plans of a change mark no plan as recommended

  Rule: The person confirms the change

    @stand
    Scenario: The person is asked before the plan changes
      When the person wants to change the plan to "Pro"
      Then the person is told "Switch to 250 GB monthly?"
      And the person is told "Charged now"

    @stand
    Scenario: The plan changes once the person confirms
      Given the person wants to change the plan to "Pro"
      When the person confirms the switch to "Pro"
      Then the subscription shows the plan "Pro" with 250 GB

    @stand
    Scenario: A cancelled change keeps the plan
      When the person wants to change the plan to "Pro"
      And the person cancels the switch
      Then the subscription shows the plan "Basic" with 10 GB
