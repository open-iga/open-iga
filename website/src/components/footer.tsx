import type { SiteContent } from '../content/types.ts';

type FooterProps = {
    footer: SiteContent['footer'];
};

export function Footer({ footer }: FooterProps) {
    return (
        <footer className="foot">
            <span>{footer.text}</span>
            <nav className="foot-nav" aria-label={footer.navLabel}>
                {footer.links.map((link) => (
                    <a key={link.href} href={link.href}>
                        {link.label}
                    </a>
                ))}
            </nav>
        </footer>
    );
}
