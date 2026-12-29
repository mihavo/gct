import { describe, test } from "vitest"
import { expectSoonAt, expectSoonInNavigation } from "./soon"

describe("the Tailer page", () => {
  test("is in the navigation, says it comes soon and can't be opened", async () => {
    await expectSoonInNavigation("Tailer")
  })

  test("says it comes soon at its own address and asks no program", async () => {
    await expectSoonAt("/tailer", "Tailer")
  })
})
