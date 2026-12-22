import { get as getConfig } from "./config.js";

export const Chromecast = new class ChromecastManager {
    init() {
        if (navigator.onLine === false) return Promise.resolve();
        if (!getConfig("enable_chromecast", false)) {
            return Promise.resolve();
        } else if (!("chrome" in window)) {
            return Promise.resolve();
        } else if (location.hostname === "localhost" || location.hostname === "127.0.0.1") {
            return Promise.resolve();
        }
        return new Promise((resolve) => {
            if (document.head.querySelector("script#chromecast")) return resolve(null);
            const script = document.createElement("script");
            script.id = "chromecast";
            script.src = "https://www.gstatic.com/cv/js/sender/v1/cast_sender.js?loadCastFramework=1";
            script.onerror = () => resolve(null);
            window["__onGCastApiAvailable"] = function(isAvailable) {
                if (isAvailable) window.cast.framework.CastContext.getInstance().setOptions({
                    receiverApplicationId: window.chrome.cast.media.DEFAULT_MEDIA_RECEIVER_APP_ID,
                    autoJoinPolicy: window.chrome.cast.AutoJoinPolicy.ORIGIN_SCOPED,
                });
                resolve(null);
            };
            document.head.appendChild(script);
        });
    }

    createLink(apiPath) {
        const target = new URL(location.origin + apiPath);
        const shareID = new URLSearchParams(location.search).get("search");
        if (shareID) target.searchParams.append("share", shareID);
        return target.toString();
    }

    createRequest(mediaInfo) {
        // The session token is not put in the media URL: the server no longer accepts
        // tokens from the URL, and a URL leaks through logs and the Cast receiver.
        return new window.chrome.cast.media.LoadRequest(mediaInfo);
    }

    context() {
        if (!window.chrome?.cast?.isAvailable) return;
        return window.cast.framework.CastContext.getInstance();
    }

    session() {
        const context = this.context();
        if (!context) return;
        return context.getCurrentSession();
    }

    media() {
        const session = this.session();
        if (!session) return;
        return session.getMediaSession();
    }
}();
