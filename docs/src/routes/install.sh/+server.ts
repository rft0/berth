import script from '../../../../install.sh?raw';

export const prerender = true;

/** The install script of the repository, at a short address. */
export const GET = () => new Response(script.replaceAll('\r\n', '\n'), { headers: { 'content-type': 'text/plain; charset=utf-8' } });
