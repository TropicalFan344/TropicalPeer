// The words codes are made of, so a misspelt one is caught here instead of
// using up one of the code's few tries. The same list as in
// internal/pairing/code.go, which checks this copy in its tests.
export const words = new Set(
  `
  acorn agave almond amber anchor apple apricot arch aspen atlas aurora autumn
  badger bamboo banana banyan basil bay beach beacon bear berry birch bison
  blaze bloom blossom boat bongo breeze brook bubble cactus calm camel canoe
  canyon cape cashew cedar cherry citrus clam cliff cloud clover cobalt coconut
  comet conch coral cosmos cove coyote crab crane creek cricket cypress dahlia
  daisy delta desert dew dingo dolphin dove dragon drift dune eagle echo
  eclipse ember emerald falcon fennel fern fig finch firefly fjord flamingo
  flint forest fox frost galaxy gecko geyser ginger glacier glade gorilla grape
  grove guava gull harbor hawk hazel heron hibiscus hill honey horizon hummingbird
  iguana indigo iris island ivory ivy jade jaguar jasmine jelly jungle juniper
  kayak kelp kestrel kiwi koala lagoon lake lark lava lemon leopard lily
  lime lion lotus lunar lychee lynx macaw mango mangrove maple marble marina
  marsh meadow melon mesa meteor mint mist monsoon moon moss mountain nectar
  nebula nutmeg oasis ocean olive onyx orange orbit orca orchid osprey otter
  owl oyster palm panda papaya parrot peach peak pearl pebble pelican pepper
  petal pine plum polar pollen pond poppy prairie puffin puma quartz quail
  rain raven reef ridge river robin rose ruby saffron sage salmon sand
  sapphire savanna seal shell shore sierra sky sloth snow solar sparrow spice
  spruce squid star stone storm summit sun swan tamarind tango tapir tea
  thunder tide tiger toucan trail tulip tundra turtle twilight valley vanilla
  velvet violet volcano walnut walrus wave whale willow wind wolf yak zebra
`
    .trim()
    .split(/\s+/),
)
