@server
Feature: MCP server
  As an MCP client
  I want the MyWay tools to be discoverable
  So that an assistant can use them safely

  Scenario: The three tools are listed as read-only
    Then the tools "search_cars, get_car, list_dealers" are listed

  Scenario: The server reports its name and version
    Then the server is "myway" version "dev"
