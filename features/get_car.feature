@get_car
Feature: Car details
  As someone comparing used cars
  I want the equipment, battery, warranty and seller comment of one car
  So that I can judge it without opening the website

  Scenario: A complete listing, looked up by its URL
    When I call "get_car" with:
      """
      {"car": "https://www.myway.be/nl/aanbod-tweedehandswagens/volkswagen/id.3/11111111-1111-4111-8111-111111111111/"}
      """
    Then the call succeeds
    And "id" is "11111111-1111-4111-8111-111111111111"
    And "title" is "Volkswagen ID.3"
    And "first_registration" is "07/2022"
    And "price_eur" is "26990"
    And "mileage_km" is "44300"
    And "power_kw" is "150"
    And "power_hp" is "204"
    And "created_at" is "2026-12-01T10:00:00+00:00"
    And "updated_at" is "2026-12-27T10:00:00+00:00"
    And "availability" is "2027-01-04"
    And "carpass" is "https://public.car-pass.be/vhr/x"
    And "equipment" has 2 items
    And "images" has 5 items
    And "seller_comment" is "Met warmtepomp, eerste eigenaar"
    And "battery.capacity_kwh" is "77"
    And "battery.state_of_health_percent" is "94"
    And "battery.charge_10_80_min" is "30"
    And "battery.certificate_url" is "https://www.myway.be/api/vehicle/1/battery-certificate"
    And "dealer.municipality" is "Aarschot"
    And "dealer.tel" is "+32 16 00 00 00"
    And "tow_hitch.status" is "yes"
    And "camera_360.status" is "yes"

  Scenario: Labels drop internal filters and duplicates
    When I call "get_car" with:
      """
      {"car": "11111111-1111-4111-8111-111111111111"}
      """
    Then "labels" has 2 items
    And "labels.0" is "2 jaar extra garantie"
    And "labels.1" is "Certified Battery"

  @issue-3
  Scenario: Warranty years and extended-warranty labels are separate
    When I call "get_car" with:
      """
      {"car": "11111111-1111-4111-8111-111111111111"}
      """
    Then "warranty_years" is "1"
    And "extra_warranty" has 1 item
    And "extra_warranty.0.label" is "2 jaar extra garantie"
    And "extra_warranty.0.years" is "2"

  @issue-1
  Scenario: A heat pump mentioned by the seller is reported with its source
    When I call "get_car" with:
      """
      {"car": "11111111-1111-4111-8111-111111111111"}
      """
    Then "heat_pump.status" is "yes"
    And "heat_pump.source" is "seller comment text"

  @issue-1
  Scenario: A heat pump that is standard on the model is reported as standard
    When I call "get_car" with:
      """
      {"car": "22222222-2222-4222-8222-222222222222"}
      """
    Then "title" is "Audi Q6 e-tron"
    And "heat_pump.status" is "standard"
    And "heat_pump.source" contains "https://"
    And "tow_hitch.status" is "prepared"

  @issue-1
  Scenario: A model where the heat pump is optional gets a note
    When I call "get_car" with:
      """
      {"car": "33333333-3333-4333-8333-333333333333"}
      """
    Then "heat_pump.status" is "not mentioned"
    And "heat_pump.note" contains "optional"

  Scenario: Missing data is left out instead of guessed
    When I call "get_car" with:
      """
      {"car": "22222222-2222-4222-8222-222222222222"}
      """
    Then "first_registration" is "2025"
    And "price_eur" is "0"
    And "warranty_years" is absent
    And "battery" is absent
    And "images" is absent
    And "carpass" is absent
    And "labels.0" is "Audi Approved plus"
    And "seller_comment" is "Netjes onderhouden"

  Scenario: Unreadable fields are ignored
    When I call "get_car" with:
      """
      {"car": "33333333-3333-4333-8333-333333333333"}
      """
    Then the call succeeds
    And "equipment" has 0 items
    And "images" is absent
    And "seller_comment" is absent
    And "battery" is absent

  Scenario: A sold or removed car is reported as not found
    When I call "get_car" with:
      """
      {"car": "44444444-4444-4444-8444-444444444444"}
      """
    Then the call fails with "not found"

  Scenario Outline: Only MyWay ids and URLs are accepted
    When I call "get_car" with:
      """
      {"car": "<car>"}
      """
    Then the call fails with "<error>"

    Examples:
      | car                                                           | error                      |
      | abc                                                           | no listing id              |
      | https://example.com/cars/11111111-1111-4111-8111-111111111111 | only myway.be listing URLs |

  Scenario: API failures are reported
    Given the MyWay API answers every request with HTTP 502
    When I call "get_car" with:
      """
      {"car": "11111111-1111-4111-8111-111111111111"}
      """
    Then the call fails with "HTTP 502"
