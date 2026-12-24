import { OpenIgaConnector, sendEmail } from '@open-iga/connector-sdk';

// A basic connector for the CLI tests. Its one operation sends a credentials email and returns one person with the
// email domain from the config and the input cursor.
const testConnector = new OpenIgaConnector({
    type: 'source',
    name: 'Test',
    description: 'Connector for the open-iga CLI tests',
    config: [{ name: 'TEST_EMAIL_DOMAIN', description: 'Email domain of the listed people', required: true }],
    allowedDomains: ['api.example.com'],
});

testConnector.registerIdentities('person', {
    type: 'list',
    description: 'List people',
    endpoints: [{ method: 'GET', url: 'https://api.example.com/people', description: 'List people' }],
    handler: async ({ config, input }) => {
        sendEmail({
            template: 'credentials',
            reason: 'onboarded',
            system: 'Test',
            loginUrl: 'https://login.example.com',
            username: 'ada',
            password: 'S3cret!pw',
            passwordChangeRequired: true,
        });

        const person = {
            identityId: 'ada',
            status: 'active' as const,
            email: `ada@${config.TEST_EMAIL_DOMAIN}`,
            firstname: 'Ada',
            lastname: 'Lovelace',
        };

        return { identities: [person], ...(input.cursor && { nextCursor: input.cursor }) };
    },
});

export default testConnector;
