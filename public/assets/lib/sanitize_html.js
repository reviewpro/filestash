// Tags kept from untrusted HTML. Every other element is unwrapped (its text is kept), except
// the ones in DROPPED_TAGS, which are removed with their content.
const ALLOWED_TAGS = new Set([
    "A", "B", "BR", "CODE", "DIV", "EM", "H1", "H2", "H3", "H4", "H5", "H6", "HR", "I",
    "LI", "OL", "P", "PRE", "SMALL", "SPAN", "STRONG", "SUB", "SUP", "TABLE", "TBODY",
    "TD", "TH", "THEAD", "TR", "U", "UL",
]);
const DROPPED_TAGS = new Set([
    "SCRIPT", "STYLE", "IFRAME", "FRAME", "FRAMESET", "OBJECT", "EMBED", "TEMPLATE",
    "NOSCRIPT", "SVG", "MATH", "FORM", "INPUT", "BUTTON", "TEXTAREA", "SELECT", "LINK",
    "META", "BASE", "IMG", "VIDEO", "AUDIO", "SOURCE", "PICTURE", "CANVAS",
]);
const SAFE_URL = /^(https?:|mailto:)/i;

/**
 * Turns untrusted HTML, such as a popup written inside a user's GeoJSON file, into DOM nodes
 * that cannot run script, submit a form or load a resource.
 *
 * The input is parsed with DOMParser, which builds an inert document: no script runs and no
 * event handler or resource load fires during parsing. The result is then rebuilt node by
 * node in the current document: only the tags of ALLOWED_TAGS are recreated, with no
 * attribute except `title`, and `href` on links when it is an http, https or mailto URL
 * (links open in a new tab without a referrer). Any other element is unwrapped, and the
 * elements of DROPPED_TAGS (script, style, frames, forms, media, svg) are removed with their
 * content.
 *
 * @param {string} html - untrusted HTML; null, undefined and "" give an empty fragment
 * @returns {DocumentFragment} nodes safe to append to the page
 */
export function sanitizeHTML(html) {
    const $out = document.createDocumentFragment();
    if (html === null || html === undefined || html === "") return $out;
    const doc = new window.DOMParser().parseFromString(String(html), "text/html");
    copyChildren(doc.body, $out);
    return $out;
}

/**
 * Returns a text node with str shown as written, never interpreted as HTML.
 *
 * @param {string} str - any value; null and undefined give an empty text
 * @returns {Text}
 */
export function textNode(str) {
    return document.createTextNode(str === null || str === undefined ? "" : String(str));
}

function copyChildren($from, $to) {
    for (const $node of Array.from($from.childNodes)) {
        if ($node.nodeType === window.Node.TEXT_NODE) {
            $to.appendChild(document.createTextNode($node.textContent));
            continue;
        }
        if ($node.nodeType !== window.Node.ELEMENT_NODE) continue;
        const tag = $node.tagName.toUpperCase();
        if (DROPPED_TAGS.has(tag)) continue;
        if (!ALLOWED_TAGS.has(tag)) {
            copyChildren($node, $to);
            continue;
        }
        const $el = document.createElement(tag);
        const title = $node.getAttribute("title");
        if (title !== null) $el.setAttribute("title", title);
        if (tag === "A") {
            const href = ($node.getAttribute("href") || "").trim();
            if (SAFE_URL.test(href)) {
                $el.setAttribute("href", href);
                $el.setAttribute("target", "_blank");
                $el.setAttribute("rel", "noopener noreferrer");
            }
        }
        copyChildren($node, $el);
        $to.appendChild($el);
    }
}
