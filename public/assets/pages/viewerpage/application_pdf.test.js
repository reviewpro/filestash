// @vitest-environment jsdom
import { describe, it, expect, vi } from "vitest";
import ctrlPDF from "./application_pdf.js";

describe("PDF viewer", () => {
    // Regression for CVE-2024-4367: with eval allowed, pdf.js compiled font programs with
    // `new Function`, so a crafted PDF ran script on the portal.
    it("opens documents with pdf.js eval turned off", () => {
        document.head.innerHTML = `<base href="/">`;
        const getDocument = vi.fn(() => ({ promise: new Promise(() => {}) }));
        window.pdfjsLib = { getDocument };

        ctrlPDF(($page) => document.body.replaceChildren($page), {
            getFilename: () => "report.pdf",
            getDownloadUrl: () => "api/files/cat?path=%2Freport.pdf",
        });

        expect(getDocument).toHaveBeenCalledTimes(1);
        expect(getDocument.mock.calls[0][0]).toEqual({
            url: "/api/files/cat?path=%2Freport.pdf",
            isEvalSupported: false,
        });
    });
});
