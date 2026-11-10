# @cclan/portal: the federation's front door, e.g. zuzalu.ink.
#
# Three shapes: a directory of static files from the repo (root, such as the
# order wizard), a redirect to a site hosted elsewhere, or a directory page
# rendered from the spec. Every shape publishes the registry at
# /.well-known/cclan/registry.json: the list of cities, their stage and the
# taken and reserved names, which the order site's /api/check and progress
# page read. With `api`, /api/* goes to the order backend on that port.
{ directory, ... }:
{
  _class = "clan.service";
  manifest.name = "@cclan/portal";
  manifest.description = "The federation's front door (the order site) with its registry";
  manifest.categories = [ "Social" ];
  manifest.readme = builtins.readFile ./README.md;
  manifest.exports.out = [ "endpoints" ];

  roles.default = {
    description = "Serves the portal from this machine.";
    interface =
      { lib, ... }:
      let
        inherit (lib) mkOption types;
      in
      {
        options = {
          hostname = mkOption { type = types.str; };
          root = mkOption {
            type = types.nullOr types.str;
            default = null;
            description = "Directory inside the repository with the site's files.";
          };
          redirect = mkOption {
            type = types.nullOr types.str;
            default = null;
          };
          page = mkOption {
            type = types.nullOr (types.attrsOf types.anything);
            default = null;
            description = "What to render when there is neither root nor redirect.";
          };
          registry = mkOption {
            type = types.nullOr (types.attrsOf types.anything);
            default = null;
            description = "The federation registry, published at /.well-known/cclan/registry.json.";
          };
          api = mkOption {
            type = types.nullOr types.port;
            default = null;
            description = "Port of the order backend that answers /api/*.";
          };
        };
      };

    perInstance =
      { settings, mkExports, ... }:
      {
        exports = mkExports { endpoints.hosts = [ settings.hostname ]; };

        nixosModule =
          { lib, pkgs, ... }:
          let
            esc = lib.escapeXML;
            page = settings.page or { };
            get = k: if page ? ${k} && page.${k} != null then toString page.${k} else "";
            city =
              c:
              let
                name = esc (c.display or c.name);
                where = if c ? url then ''<a href="${esc c.url}">${name}</a>'' else name;
                window = lib.optionalString (c ? window) " &middot; ${esc c.window}";
                about = lib.optionalString (c ? about) "<br>${esc c.about}";
              in
              "<li>${where} <span>${esc c.domain} &middot; ${esc c.kind} &middot; ${esc c.status}${window}</span>${about}</li>";
            html = ''
              <!doctype html>
              <html lang="en">
              <meta charset="utf-8">
              <meta name="viewport" content="width=device-width, initial-scale=1">
              <title>${esc (get "title")}</title>
              <style>
                body { font: 16px/1.6 ui-monospace, SFMono-Regular, Menlo, monospace; max-width: 42rem; margin: 4rem auto; padding: 0 1rem; color: #282a36; background: #fffdf5; }
                h1 { font-size: 1.4rem; margin: 0; border-bottom: 2px solid #bd93f9; display: inline-block; }
                ul { padding-left: 1.2rem; } span { color: #5c5c5c; } a { color: #9a4fd1; }
                footer { margin-top: 3rem; color: #5c5c5c; font-size: .85rem; }
              </style>
              <h1>${esc (get "title")}</h1>
              <p>${esc (get "summary")}</p>
              ${lib.optionalString ((page.cities or [ ]) != [ ]) "<h2>cities</h2><ul>${lib.concatMapStrings city page.cities}</ul>"}
              <p><a href="/.well-known/cclan/registry.json">registry.json</a></p>
              <footer>sibian-os nodes, deployed with cclan on clan</footer>
              </html>
            '';
            files =
              if settings.root != null then
                builtins.path {
                  name = "cclan-portal-root";
                  path = "${directory}/${settings.root}";
                }
              else
                pkgs.writeTextDir "index.html" html;
            site = pkgs.runCommand "cclan-portal-${settings.hostname}" { } ''
              mkdir -p "$out"
              cp -r ${files}/. "$out/"
              chmod -R u+w "$out"
              ${lib.optionalString (settings.registry != null) ''
                mkdir -p "$out/.well-known/cclan"
                cp ${pkgs.writeText "registry.json" (builtins.toJSON settings.registry)} "$out/.well-known/cclan/registry.json"
              ''}
            '';
          in
          {
            services.caddy = {
              enable = true;
              virtualHosts.${settings.hostname}.extraConfig =
                if settings.redirect != null then
                  "redir ${settings.redirect}{uri} 302"
                else
                  ''
                    header /.well-known/cclan/* Access-Control-Allow-Origin *
                    ${lib.optionalString (settings.api != null) "reverse_proxy /api/* 127.0.0.1:${toString settings.api}"}
                    root * ${site}
                    try_files {path} {path}.html {path}/index.html
                    file_server
                  '';
            };
          };
      };
  };
}
