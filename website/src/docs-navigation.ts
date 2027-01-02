// Each doc is a full page. This replaces only the text and the menu when a reader opens another doc.
const pages = new Map<string, Promise<Document>>();
let currentPath = location.pathname;
let scrollTimer: number | undefined;

history.scrollRestoration = 'manual';

document.addEventListener('click', (event) => {
    const link = findDocLink(event.target);

    if (!link || event.defaultPrevented || event.button !== 0 || hasModifierKey(event)) {
        return;
    }

    const isSamePage = link.pathname === currentPath;

    if (isSamePage && link.hash) {
        return;
    }

    event.preventDefault();
    closeMenus();

    if (isSamePage) {
        scrollTo({ top: 0 });

        return;
    }

    saveScrollPosition();
    history.pushState(null, '', link.href);
    void showPage(0);
});

document.addEventListener('pointerover', (event) => {
    const link = findDocLink(event.target);

    if (link && link.pathname !== currentPath) {
        loadPage(link.pathname).catch(() => undefined);
    }
});

addEventListener('popstate', (event) => {
    const { scrollY: savedScroll = 0 } = (event.state ?? {}) as { scrollY?: number };

    if (location.pathname === currentPath) {
        showPosition(savedScroll);

        return;
    }

    void showPage(savedScroll);
});

addEventListener('scroll', () => {
    clearTimeout(scrollTimer);
    scrollTimer = window.setTimeout(saveScrollPosition, 150);
});

restoreScrollAfterReload();

function findDocLink(target: EventTarget | null): HTMLAnchorElement | null {
    const link = target instanceof Element ? target.closest('a') : null;

    return link?.origin === location.origin && link.pathname.startsWith('/docs/') ? link : null;
}

function hasModifierKey(event: MouseEvent): boolean {
    return event.metaKey || event.ctrlKey || event.shiftKey || event.altKey;
}

function loadPage(path: string): Promise<Document> {
    const loadedPage = pages.get(path);

    if (loadedPage) {
        return loadedPage;
    }

    const page = fetchPage(path);

    pages.set(path, page);
    page.catch(() => pages.delete(path));

    return page;
}

async function fetchPage(path: string): Promise<Document> {
    const response = await fetch(path);

    if (!response.ok) {
        throw new Error(`${path}: ${response.status}`);
    }

    return new DOMParser().parseFromString(await response.text(), 'text/html');
}

async function showPage(scrollPosition: number): Promise<void> {
    const path = location.pathname;

    clearTimeout(scrollTimer);

    try {
        const page = await loadPage(path);

        // The reader opened another page while this one was loading.
        if (path !== location.pathname) {
            return;
        }

        replacePage(page);
        currentPath = path;
        showPosition(scrollPosition);
    } catch {
        location.reload();
    }
}

function replacePage(page: Document): void {
    const content = page.querySelector('.docs');

    // After a deploy, the new page can need other styles than the open one.
    if (!content || getStylesheet(page) !== getStylesheet(document)) {
        throw new Error('The page does not match the open one.');
    }

    document.title = page.title;
    document.querySelector('.docs')?.replaceWith(document.importNode(content, true));
    document.querySelector<HTMLElement>('.docs-title')?.focus({ preventScroll: true });
}

function getStylesheet(page: Document): string | null | undefined {
    return page.querySelector('link[rel="stylesheet"]')?.getAttribute('href');
}

function showPosition(scrollPosition: number): void {
    const target = location.hash ? document.getElementById(location.hash.slice(1)) : null;

    if (target && scrollPosition === 0) {
        target.scrollIntoView();
    } else {
        scrollTo({ top: scrollPosition });
    }
}

function saveScrollPosition(): void {
    history.replaceState({ scrollY }, '');
}

function restoreScrollAfterReload(): void {
    const { scrollY: savedScroll } = (history.state ?? {}) as { scrollY?: number };

    if (savedScroll) {
        scrollTo({ top: savedScroll });
    }
}

function closeMenus(): void {
    for (const menu of document.querySelectorAll('details[open]')) {
        menu.removeAttribute('open');
    }
}
