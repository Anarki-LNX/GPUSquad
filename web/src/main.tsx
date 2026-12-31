// Starts the UI: settings first, so that no wrong colours flash up.
import "@fontsource-variable/mona-sans/standard.css";
import "./styles/base.css";
import "./styles/stage.css";
import "./styles/pages.css";
import "./styles/squad.css";
import "./styles/orbit.css";
import "./styles/mobile.css";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { connect } from "./lib/server";
import { applySettings, followAddress, settings } from "./lib/settings";

applySettings();
settings.subscribe(applySettings);
followAddress();
void connect();
createRoot(document.getElementById("root")!).render(<App />);
