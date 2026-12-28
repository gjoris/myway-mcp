package myway

// The queries below are trimmed copies of the ones in the MyWay frontend
// JavaScript (query names Vehicles, Vehicle, Dealerships, VehiclesFilter and
// the anonymous cities lookup of the postcode/radius filter), as found on
// 2026-12-28. The API has introspection disabled, so these field names are the
// only documented contract; if the site changes them, these break.

const queryVehicles = `query Vehicles($first: Int, $after: String, $orderBy: [String], $makeFamilies: String, $modelFamilies: String, $fuels: String, $priceMin: Float, $priceMax: Float, $firstRegistrationYearMin: Float, $mileageMax: Float, $zipRadius: String, $sold: Boolean) {
  vehiclesV3(first: $first, after: $after, orderBy: $orderBy, makeFamilies: $makeFamilies, modelFamilies: $modelFamilies, fuels: $fuels, priceMin: $priceMin, priceMax: $priceMax, firstRegistrationYearMin: $firstRegistrationYearMin, mileageMax: $mileageMax, zipRadius: $zipRadius, sold: $sold) {
    totalCount
    edges {
      node {
        reference
        identification
        url
        availability
        make
        makeKey
        model
        modelKey
        modelFamilyKey
        version
        firstRegistrationMonth
        firstRegistrationYear
        mileage
        fuel
        fuelKey
        gearbox
        price
        batteryCapacity
        wltpKmRange
        kw
        sold
        reserved
        warranty
        dealer { name postal city latitude longitude }
      }
    }
    pageInfo { hasNextPage endCursor }
  }
}`

const queryVehicle = `query Vehicle($reference: String!) {
  vehicle(reference: $reference) {
    reference
    identification
    url
    creationDate
    lastUpdate
    availability
    make
    model
    version
    firstRegistrationMonth
    firstRegistrationYear
    mileage
    kw
    hp
    fuel
    gearbox
    body
    doors
    seats
    exteriorColor
    interiorColor
    price
    sold
    reserved
    warranty
    carpass
    images
    equipments
    comments
    labelsV2 { key name description warrantyData }
    battery {
      capacity
      remainingCapacityPercentage
      remainingCapacityAbsolute
      originalCapacityAbsolute
      chargingTime10to80Minutes
      certificateUrl
    }
    dealer { name address postal city tel latitude longitude }
  }
}`

const queryDealerships = `query Dealerships {
  dealerships {
    id
    reference
    name
    address
    postal
    city
    tel
    latitude
    longitude
    dealershipType
    vehiclesCount
    group { key }
  }
}`

const queryCities = `query ($countryAlpha2Code: String, $search: String) {
  cities(countryAlpha2Code: $countryAlpha2Code, search: $search) {
    id
    name
    postalCode
    latitude
    longitude
  }
}`

const queryFilters = `query VehiclesFilter($params: VehiclesFilterParamType!) {
  vehiclesFilter(params: $params) {
    makes { key description }
    models { key makeKey description }
    fuelTypes { key description }
  }
}`
