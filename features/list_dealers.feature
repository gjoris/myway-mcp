@list_dealers
Feature: Dealers
  As someone planning test drives
  I want MyWay's dealers with their location
  So that I know which ones are close

  Scenario: All dealers
    When I call "list_dealers"
    Then the call succeeds
    And "count" is "4"
    And "note" contains "one entry per brand"
    And "dealers.0.name" is "D'Ieteren Mobility Center Boortmeerbeek"
    And "dealers.0.group" is "dieteren_mobility_company"
    And "dealers.0.lat" is "50.965099"
    And "dealers.2.group" is absent

  Scenario: Filter on name or town
    When I call "list_dealers" with:
      """
      {"query": "AARSCHOT"}
      """
    Then "count" is "1"
    And "dealers.0.municipality" is "Aarschot"

  Scenario: Sorted by distance from a postcode
    When I call "list_dealers" with:
      """
      {"postcode": "1000"}
      """
    Then "origin.name" is "Brussel"
    And "dealers.0.distance_km" is "20.9"
    And "dealers.1.distance_km" is "36.3"
    And "dealers.2.distance_km" is "76.3"
    And "dealers.3.distance_km" is absent

  Scenario: Only dealers within a radius
    When I call "list_dealers" with:
      """
      {"postcode": "1000", "radius_km": 40}
      """
    Then "count" is "2"
    And "dealers.1.municipality" is "Aarschot"

  Scenario Outline: Invalid input is rejected
    When I call "list_dealers" with:
      """
      <args>
      """
    Then the call fails with "<error>"

    Examples:
      | args                 | error                         |
      | {"radius_km": 10}    | radius_km requires a postcode |
      | {"postcode": "9999"} | not known to MyWay            |

  Scenario: API failures are reported
    Given the MyWay API answers every request with HTTP 500
    When I call "list_dealers"
    Then the call fails with "HTTP 500"
