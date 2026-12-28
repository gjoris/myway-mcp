@search_cars
Feature: Search used cars
  As someone looking for a used car
  I want to search MyWay's stock with filters
  So that I see matching cars, their price and how far away they are

  Scenario: Electric cars around a postcode
    When I call "search_cars" with:
      """
      {"fuel": "elektrisch", "postcode": "1000"}
      """
    Then the call succeeds
    And the last "vehicles" request had "zipRadius" = "5443|50|1000|Brussel"
    And the last "vehicles" request had "fuels" = "electric"
    And the last "vehicles" request had "orderBy" = "["price"]"
    And the last "vehicles" request had "sold" = "false"
    And "origin.name" is "Brussel"
    And "origin.radius_km" is "50"
    And "total_matching_on_site" is "5"
    And "returned" is "4"
    And "truncated" is "false"
    And the cars are:
      | id | title              | price_eur | mileage_km | first_registration | battery_kwh | battery_source | distance_km | reserved |
      | a1 | Volkswagen ID.Polo | 29990     | 5000       | 03/2026            | 52          | version text   | 20.9        |          |
      | a2 | Volkswagen ID.3    | 26990     | 44300      | 07/2022            | 77          | site           | 36.3        | true     |
      | a4 | BMW i4             | 0         | 0          | 2024               |             |                |             |          |
      | a6 | Skoda Enyaq        | 39990     | 0          |                    |             |                | 24.8        |          |
    And "cars.0.url" is "https://www.myway.be/nl/aanbod-tweedehandswagens/volkswagen/polo/a1/"
    And "cars.2.url" is "https://www.myway.be/nl/aanbod-tweedehandswagens/bmw/i4/a4/"
    And "cars.3.url" is ""
    And "cars.0.wltp_range_km" is "450"
    And "cars.0.power_kw" is "155"
    And "cars.0.warranty_years" is "2"
    And "cars.0.availability" is "2027-01-04"
    And "cars.0.dealer" is "D'Ieteren Mobility Center Boortmeerbeek"
    And "cars.0.municipality" is "Boortmeerbeek"

  Scenario Outline: Sort orders are passed to the site
    When I call "search_cars" with:
      """
      {"sort": "<sort>"}
      """
    Then the call succeeds
    And the last "vehicles" request had "orderBy" = "<order_by>"

    Examples:
      | sort   | order_by                    |
      | price  | ["price"]                   |
      | -price | ["-price"]                  |
      | mileage| ["mileage"]                 |
      | year   | ["firstRegistrationYear"]   |
      | -year  | ["-firstRegistrationYear"]  |

  Scenario: Sorting by distance puts cars without a known distance last
    When I call "search_cars" with:
      """
      {"fuel": "electric", "postcode": "1000", "sort": "distance"}
      """
    Then the cars are:
      | id | distance_km |
      | a1 | 20.9        |
      | a6 | 24.8        |
      | a2 | 36.3        |
      | a4 |             |

  Scenario: Price, year and mileage filters are passed to the site
    When I call "search_cars" with:
      """
      {"price_min": 15000, "price_max": 30000, "year_min": 2022, "mileage_max": 50000}
      """
    Then the call succeeds
    And the last "vehicles" request had "priceMin" = "15000"
    And the last "vehicles" request had "priceMax" = "30000"
    And the last "vehicles" request had "firstRegistrationYearMin" = "2022"
    And the last "vehicles" request had "mileageMax" = "50000"
    And the last "vehicles" request had no "zipRadius"

  Scenario: The radius is limited to what the site offers
    When I call "search_cars" with:
      """
      {"postcode": "1000", "radius_km": 400}
      """
    Then the last "vehicles" request had "zipRadius" = "5443|310|1000|Brussel"
    And "origin.radius_km" is "310"

  Scenario: Reserved cars can be left out
    When I call "search_cars" with:
      """
      {"fuel": "electric", "exclude_reserved": true}
      """
    Then the cars are:
      | id |
      | a1 |
      | a4 |
      | a6 |

  Scenario: Results stop at max_results
    When I call "search_cars" with:
      """
      {"fuel": "electric", "max_results": 1}
      """
    Then "returned" is "1"
    And "truncated" is "true"
    And the API received 1 request

  Scenario: A very large max_results is capped and returns everything
    When I call "search_cars" with:
      """
      {"fuel": "electric", "max_results": 5000}
      """
    Then "returned" is "4"
    And "truncated" is "false"

  Scenario: An exact model family is filtered by the site
    When I call "search_cars" with:
      """
      {"make": "Volkswagen", "model": "ID.3"}
      """
    Then the last "vehicles" request had "makeFamilies" = "volkswagen"
    And the last "vehicles" request had "modelFamilies" = "id.3"
    And "notes" has 0 items
    And the cars are:
      | id |
      | a2 |

  Scenario: A model inside a wider family is refined on the model name
    When I call "search_cars" with:
      """
      {"make": "volkswagen", "model": "ID.Polo"}
      """
    Then the last "vehicles" request had "modelFamilies" = "polo"
    And "notes.0" contains "searched in model family"
    And "total_matching_on_site" is "1"
    And the cars are:
      | id | title              |
      | a1 | Volkswagen ID.Polo |

  Scenario Outline: A model alone also selects its make
    When I call "search_cars" with:
      """
      {"model": "<model>"}
      """
    Then the last "vehicles" request had "makeFamilies" = "<make>"
    And the last "vehicles" request had "modelFamilies" = "<family>"

    Examples:
      | model   | make       | family |
      | Enyaq   | skoda      | enyaq  |
      | ID.Polo | volkswagen | polo   |

  Scenario: An unknown model is matched on model and version text
    When I call "search_cars" with:
      """
      {"make": "Volkswagen", "model": "Life"}
      """
    Then the last "vehicles" request had no "modelFamilies"
    And "notes.0" contains "not a known model family"
    And the cars are:
      | id |
      | a1 |
      | a3 |

  @issue-2
  Scenario: Free text is matched on make, model, version, dealer and town
    When I call "search_cars" with:
      """
      {"make": "Volkswagen", "query": "tsi mechelen"}
      """
    Then "total_matching_on_site" is "1"
    And the cars are:
      | id | title           |
      | a3 | Volkswagen Polo |

  Scenario: Repeated searches are served from the cache
    When I call "search_cars" twice with:
      """
      {"fuel": "electric", "max_results": 1}
      """
    Then the API received 1 request

  Scenario: An unknown make lists the known makes
    When I call "search_cars" with:
      """
      {"make": "Tesla"}
      """
    Then the call fails with "known makes: Volkswagen, Skoda, BMW"

  Scenario Outline: Invalid input is rejected
    When I call "search_cars" with:
      """
      <args>
      """
    Then the call fails with "<error>"

    Examples:
      | args                                | error                         |
      | {"fuel": "steam"}                   | unknown fuel                  |
      | {"sort": "random"}                  | unknown sort                  |
      | {"sort": "distance"}                | sort=distance requires        |
      | {"radius_km": 10}                   | radius_km requires a postcode |
      | {"postcode": "25"}                  | 4-digit Belgian postcode      |
      | {"postcode": "9999"}                | not known to MyWay            |

  Scenario Outline: API failures are reported
    Given the MyWay API answers every request with HTTP 503
    When I call "search_cars" with:
      """
      <args>
      """
    Then the call fails with "HTTP 503"

    Examples:
      | args                  |
      | {}                    |
      | {"make": "Volkswagen"} |
      | {"postcode": "1000"}  |

  Scenario: GraphQL errors are reported as a possible schema change
    Given the MyWay API answers with the GraphQL error "Cannot query field"
    When I call "search_cars"
    Then the call fails with "the site's schema may have changed"
