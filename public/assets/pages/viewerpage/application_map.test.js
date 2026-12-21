// @vitest-environment jsdom
import { describe, it, expect, beforeEach } from "vitest";
import { loadGeoJSON } from "./application_map.js";

const PAYLOAD = `<img src=x onerror="window.__xss=1">`;

// A stand-in for Leaflet that records what the viewer hands to it, and renders the layer
// control labels the way Leaflet 1.1.1 does: `span.innerHTML = " " + name`.
function fakeLeaflet() {
    const popups = [];
    const controlLabels = [];
    const layer = () => ({ addLayer() {}, addTo() { return this; } });
    window.L = {
        DomUtil: { create: (tag) => document.createElement(tag) },
        layerGroup: layer,
        circleMarker: () => ({}),
        geoJSON: (content, { onEachFeature }) => {
            for (const feature of content.features) {
                const shape = { bindPopup(p) { popups.push(p); return this; } };
                onEachFeature(feature, shape);
            }
            return { getBounds() { throw new Error("no bounds in the fake"); } };
        },
        control: {
            layers: (base, overlays) => {
                for (const name of Object.keys(overlays)) {
                    const $span = document.createElement("span");
                    $span.innerHTML = " " + name;
                    controlLabels.push($span);
                }
                return { addTo() {} };
            },
        },
    };
    return { popups, controlLabels };
}

const map = { setView() {} };
const feature = (properties) => ({ type: "Feature", properties, geometry: { type: "Point", coordinates: [0, 0] } });

beforeEach(() => {
    delete window.__xss;
});

describe("loadGeoJSON", () => {
    it("shows the feature name and text popups as text", () => {
        const { popups } = fakeLeaflet();
        loadGeoJSON(map, { type: "FeatureCollection", features: [
            feature({ "name": PAYLOAD }),
            feature({ "popup::type": "text", "popup::content": PAYLOAD }),
        ] });
        expect(popups).toHaveLength(2);
        for (const $popup of popups) {
            expect(typeof $popup).not.toBe("string");
            expect($popup.querySelector("img")).toBeNull();
            expect($popup.textContent).toBe(PAYLOAD);
        }
    });

    it("sanitizes html popups", () => {
        const { popups } = fakeLeaflet();
        loadGeoJSON(map, { type: "FeatureCollection", features: [
            feature({ "popup::type": "html", "popup::content": `<b>Rome</b>${PAYLOAD}` }),
        ] });
        expect(popups[0].innerHTML).toBe("<b>Rome</b>");
    });

    // Regression: the group names went to Leaflet's layer control, which writes them with
    // innerHTML, so a group name in the file ran as HTML on the portal.
    it("escapes the group names shown in the layer control", () => {
        const { controlLabels } = fakeLeaflet();
        loadGeoJSON(map, { type: "FeatureCollection", features: [feature({ "group": PAYLOAD })] });
        expect(controlLabels).toHaveLength(1);
        expect(controlLabels[0].querySelector("img")).toBeNull();
        expect(controlLabels[0].textContent).toBe(" " + PAYLOAD);
    });

    it("shows no layer control when every feature is in the default group", () => {
        const { controlLabels } = fakeLeaflet();
        loadGeoJSON(map, { type: "FeatureCollection", features: [feature({ "name": "a" })] });
        expect(controlLabels).toHaveLength(0);
    });
});
