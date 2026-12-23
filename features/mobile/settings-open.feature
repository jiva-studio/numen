Feature: Opening the settings on the phone

  As a person who changes the settings of Numen on a phone
  I want the settings to be complete when they open
  So that nothing moves while I choose

  Rule: The settings open with everything the phone knows

    Scenario: The settings open with every section
      Given Numen is open on the phone
      When the person opens the settings on the phone
      Then the phone shows every section of the settings
      And no section is added after the settings open

    Scenario: The settings name the identity of the phone
      Given the phone has an identity
      And Numen is open on the phone
      When the person opens the settings on the phone
      Then the phone shows the identity
      And the phone does not offer to create an identity

    Scenario: The settings offer an identity only when the phone has none
      Given the phone has no identity
      And Numen is open on the phone
      When the person opens the settings on the phone
      Then the phone offers to create an identity

  Rule: The choice of the person stays

    Scenario: A value the person changes is kept while the settings are read again
      Given the sync interval is "1 minute"
      And the phone reads the settings again
      When the person changes the sync interval to "5 minutes"
      Then the phone shows the sync interval "5 minutes"
