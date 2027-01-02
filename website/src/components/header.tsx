import type { MouseEvent } from 'react';
import type { SiteContent } from '../content/types.ts';

type HeaderProps = {
    site: SiteContent;
    homeHref?: string;
};

function closeMenu(event: MouseEvent<HTMLAnchorElement>): void {
    const details = event.currentTarget.closest('details');

    if (details) {
        details.open = false;
    }
}

export function Header({ site, homeHref = '#top' }: HeaderProps) {
    return (
        <header className="head">
            <a className="head-logo" href={homeHref} aria-label={site.homeLabel}>
                <img src="/logo.svg" alt={site.logoAlt} width={157} height={34} />
            </a>

            <nav className="nav" aria-label={site.navLabel}>
                {site.nav.map((item) => (
                    <a key={item.href} href={item.href}>
                        {item.label}
                    </a>
                ))}
            </nav>

            <div className="head-actions">
                <details className="menu">
                    <summary className="menu-summary">{site.menuLabel}</summary>
                    <div className="menu-panel">
                        {site.nav.map((item) => (
                            <a key={item.href} href={item.href} onClick={closeMenu}>
                                {item.label}
                            </a>
                        ))}
                        <a href={site.github.href} onClick={closeMenu}>
                            {site.github.label}
                        </a>
                    </div>
                </details>

                <a className="gh" href={site.github.href}>
                    {site.github.label}
                </a>
            </div>
        </header>
    );
}
