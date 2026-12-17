{
  description = "go-hotspot — code complexity × churn hotspot analysis";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs { inherit system; };
        go-hotspot = pkgs.buildGoModule {
          pname = "go-hotspot";
          version = "0.5.0";
          src = ./.;
          subPackages = [ "cmd/go-hotspot" ];
          # Refreshed 2026-11-26: the previous value stopped reproducing
          # under the flake's own locked nixpkgs (the go.sum closure moved),
          # so `nix build .` failed on a specified/got mismatch before the
          # CLI could be consumed by the overview code-risk dashboard.
          vendorHash = "sha256-gxpziPVF/3gbHvTMhul/6X1zsr3Q04yH455WuUbOv/U=";
          env = {
            CGO_ENABLED = 0;
            GOEXPERIMENT = "jsonv2";
          };
          meta = with pkgs.lib; {
            description = "Code complexity × git churn hotspot analysis";
            homepage = "https://github.com/larsartmann/go-hotspot";
            license = licenses.mit;
            mainProgram = "go-hotspot";
            platforms = platforms.unix;
          };
        };
      in
      {
        packages.default = go-hotspot;

        apps = {
          build = {
            type = "app";
            program = toString (pkgs.writeShellScript "build" ''
              export GOEXPERIMENT=jsonv2
              ${pkgs.go}/bin/go build ./cmd/go-hotspot
            '');
          };

          test = {
            type = "app";
            program = toString (pkgs.writeShellScript "test" ''
              export GOEXPERIMENT=jsonv2
              ${pkgs.go}/bin/go test ./... -race -gcflags=all=-l
            '');
          };

          lint = {
            type = "app";
            program = toString (pkgs.writeShellScript "lint" ''
              export GOEXPERIMENT=jsonv2
              ${pkgs.golangci-lint}/bin/golangci-lint run ./...
            '');
          };

          format = {
            type = "app";
            program = toString (pkgs.writeShellScript "format" ''
              ${pkgs.gofumpt}/bin/gofumpt -w .
            '');
          };

          vet = {
            type = "app";
            program = toString (pkgs.writeShellScript "vet" ''
              export GOEXPERIMENT=jsonv2
              ${pkgs.go}/bin/go vet ./...
            '');
          };
        };

        devShells.default = pkgs.mkShell {
          GOEXPERIMENT = "jsonv2";
          buildInputs = with pkgs; [
            go
            golangci-lint
            gofumpt
            goreleaser
          ];
        };
      });
}
