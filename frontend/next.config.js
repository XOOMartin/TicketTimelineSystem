const os = require('os')

/** @type {import('next').NextConfig} */
const BACKEND_URL = process.env.BACKEND_URL || 'http://localhost:8000'

// The addresses other computers on the network reach this one by: its IPv4
// addresses (e.g. 192.168.68.136) and its name (e.g. lab-ph-0008.local).
// The dev server only serves its scripts to pages opened at these (or
// localhost), so coworkers can use the app from their own machines. Read at
// start-up, so a new address needs the dev server restarted.
const networkHosts = () => {
  const ips = Object.values(os.networkInterfaces())
    .flat()
    .filter((a) => a && a.family === 'IPv4' && !a.internal)
    .map((a) => a.address)
  const name = os.hostname().replace(/\.local$/, '')
  return [...ips, name, `${name}.local`]
}

const nextConfig = {
  reactStrictMode: true,
  // '*.devtunnels.ms': VS Code port forwarding URLs. '*.trycloudflare.com':
  // Cloudflare quick tunnels. A page opened at an address not listed here
  // can't reach the dev server's live updates, and Next.js reloads it every
  // ~40 seconds after giving up on them.
  allowedDevOrigins: [...networkHosts(), '*.devtunnels.ms', '*.trycloudflare.com'],
  // Proxy /api/* to the Go server so the browser never makes a
  // cross-origin request, and the session cookie stays first-party.
  async rewrites() {
    return [{ source: '/api/:path*', destination: `${BACKEND_URL}/:path*` }]
  },
  experimental: {
    // Lets `next upgrade` know this app takes security-only upgrades.
    agentUpgrade: 'security',
  },
}

module.exports = nextConfig
