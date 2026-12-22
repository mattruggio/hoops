import "@hotwired/turbo"
import { Application } from "@hotwired/stimulus"
import Chart from "controllers/chart"
import Shots from "controllers/shots"
import TimeZone from "controllers/time_zone"

const app = Application.start()
app.register("chart", Chart)
app.register("shots", Shots)
app.register("time-zone", TimeZone)
