// @vitest-environment jsdom
import { describe, it, expect, afterEach } from "vitest";
import { sanitizeHTML, textNode } from "./sanitize_html.js";

function render(html) {
    const $div = document.createElement("div");
    $div.appendChild(sanitizeHTML(html));
    return $div;
}

afterEach(() => {
    delete window.__xss;
});

describe("sanitizeHTML", () => {
    // Regression: the map viewer put popup HTML from the user's GeoJSON file into innerHTML
    // and only refused <script>, so event handlers ran on the portal.
    it("drops event handlers and never runs them", async() => {
        const $div = render(`<b onmouseover="window.__xss=1">x</b><img src=x onerror="window.__xss=1">`);
        await new Promise((done) => setTimeout(done, 50));
        expect(window.__xss).toBeUndefined();
        expect($div.innerHTML).toBe("<b>x</b>");
    });

    it("removes script, style, frames, forms and svg with their content", () => {
        const $div = render(`a<script>window.__xss=1</script><style>*{}</style><iframe src="https://e"></iframe><form action="https://e"><input name=p></form><svg><a href="javascript:1">s</a></svg>b`);
        expect($div.innerHTML).toBe("ab");
        expect(window.__xss).toBeUndefined();
    });

    it("keeps formatting tags and their text", () => {
        expect(render(`<p>Hotel <strong>Rome</strong><br><em>open</em></p><ul><li>one</li></ul>`).innerHTML)
            .toBe("<p>Hotel <strong>Rome</strong><br><em>open</em></p><ul><li>one</li></ul>");
    });

    it("unwraps unknown tags and keeps their text", () => {
        expect(render(`<marquee>moving <blink>text</blink></marquee>`).innerHTML).toBe("moving text");
    });

    it("keeps http, https and mailto links, opened in a new tab", () => {
        const $a = render(`<a href=" https://example.org/x " style="color:red" onclick="x()">site</a>`).querySelector("a");
        expect($a.getAttribute("href")).toBe("https://example.org/x");
        expect($a.getAttribute("target")).toBe("_blank");
        expect($a.getAttribute("rel")).toBe("noopener noreferrer");
        expect($a.hasAttribute("style")).toBe(false);
        expect($a.hasAttribute("onclick")).toBe(false);
        expect(render(`<a href="mailto:a@b.c">m</a>`).querySelector("a").getAttribute("href")).toBe("mailto:a@b.c");
    });

    it("drops javascript and data links but keeps the link text", () => {
        for (const href of ["javascript:alert(1)", " JaVaScRiPt:alert(1)", "data:text/html,<b>x</b>", "vbscript:x"]) {
            const $a = render(`<a href="${href}">t</a>`).querySelector("a");
            expect($a.hasAttribute("href")).toBe(false);
            expect($a.textContent).toBe("t");
        }
    });

    it("keeps only the title attribute", () => {
        expect(render(`<span title="t" class="c" id="i" style="s">x</span>`).innerHTML).toBe(`<span title="t">x</span>`);
    });

    it("returns an empty fragment for empty input", () => {
        for (const v of [null, undefined, ""]) expect(render(v).childNodes.length).toBe(0);
    });

    it("shows markup as text when given text", () => {
        expect(render("1 &lt; 2").textContent).toBe("1 < 2");
    });
});

describe("textNode", () => {
    it("never interprets HTML", () => {
        const $div = document.createElement("div");
        $div.appendChild(textNode(`<img src=x onerror="window.__xss=1">`));
        expect($div.querySelector("img")).toBeNull();
        expect($div.textContent).toBe(`<img src=x onerror="window.__xss=1">`);
    });

    it("shows null and undefined as empty", () => {
        expect(textNode(null).textContent).toBe("");
        expect(textNode(undefined).textContent).toBe("");
    });
});
