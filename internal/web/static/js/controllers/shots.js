import { Controller } from "@hotwired/stimulus"

// The entry form's quick-add buttons, and its check that something is logged.
export default class extends Controller {
  static targets = ["makes", "extra"]

  connect() {
    this.check()
  }

  add({ params: { by } }) {
    const input = this.makesTarget
    input.value = Math.min(Number(input.value) + by, Number(input.max))
    this.check()
  }

  check() {
    const blank = [this.makesTarget, ...this.extraTargets].every((input) => !input.value)
    this.makesTarget.setCustomValidity(blank ? "Enter at least one number." : "")
  }
}
