(function (window, document) {
  "use strict";

  try {
    var scriptEl = document.currentScript;
    if (!scriptEl) {
      var scripts = document.getElementsByTagName("script");
      for (var i = scripts.length - 1; i >= 0; i--) {
        if (scripts[i].src && scripts[i].src.indexOf("loja-tracker.js") !== -1) {
          scriptEl = scripts[i];
          break;
        }
      }
    }

    var tenantKey = scriptEl ? (scriptEl.getAttribute("data-tenant-key") || "").trim() : "";
    var apiUrl = scriptEl ? (scriptEl.getAttribute("data-api-url") || "").trim() : "";
    if (!apiUrl && scriptEl && scriptEl.src) {
      try {
        apiUrl = new URL(scriptEl.src, window.location.href).origin;
      } catch (_) {
        apiUrl = "";
      }
    }
    apiUrl = apiUrl.replace(/\/+$/, "");

    var cfgSearchForm = scriptEl ? scriptEl.getAttribute("data-search-form") : "";
    var cfgSearchInput = scriptEl ? scriptEl.getAttribute("data-search-input") : "";
    var cfgResultsCount = scriptEl ? scriptEl.getAttribute("data-results-count") : "";
    var cfgQueryParam = scriptEl ? scriptEl.getAttribute("data-query-param") : "";
    var autoDataLayer = !scriptEl || scriptEl.getAttribute("data-auto-datalayer") !== "false";

    var BUSCA_DEDUP_MS = 2000;
    var STORAGE_BUSCA_KEY = "loja_sdk_last_busca";
    var STORAGE_PEDIDO_PREFIX = "loja_sdk_pedido_";
    var QUEUE_STORAGE_KEY = "gatech_sdk_queue";
    var QUEUE_MAX_ITEMS = 20;
    var QUEUE_TTL_MS = 24 * 60 * 60 * 1000;
    var drainingQueue = false;

    function safeSessionGet(key) {
      try {
        return window.sessionStorage ? window.sessionStorage.getItem(key) : null;
      } catch (_) {
        return null;
      }
    }

    function safeSessionSet(key, value) {
      try {
        if (window.sessionStorage) {
          window.sessionStorage.setItem(key, value);
        }
      } catch (_) {
        // Falha silenciosa em modo privado / bloqueio de storage
      }
    }

    function lerFilaOffline() {
      try {
        if (!window.localStorage) return [];
        var raw = window.localStorage.getItem(QUEUE_STORAGE_KEY);
        if (!raw) return [];
        var lista = JSON.parse(raw);
        if (!Array.isArray(lista)) return [];
        var agora = Date.now();
        return lista.filter(function (item) {
          return (
            item &&
            typeof item.endpoint === "string" &&
            item.payload &&
            typeof item.createdAt === "number" &&
            agora - item.createdAt <= QUEUE_TTL_MS
          );
        });
      } catch (_) {
        return [];
      }
    }

    function salvarFilaOffline(lista) {
      try {
        if (!window.localStorage) return;
        if (!lista || lista.length === 0) {
          window.localStorage.removeItem(QUEUE_STORAGE_KEY);
          return;
        }
        var limitada = lista.length > QUEUE_MAX_ITEMS ? lista.slice(lista.length - QUEUE_MAX_ITEMS) : lista;
        window.localStorage.setItem(QUEUE_STORAGE_KEY, JSON.stringify(limitada));
      } catch (_) {
        // Falha silenciosa em modo privado / quota excedida
      }
    }

    function enfileirarOffline(endpoint, payload) {
      try {
        var fila = lerFilaOffline();
        fila.push({
          endpoint: endpoint,
          payload: payload,
          createdAt: Date.now()
        });
        salvarFilaOffline(fila);
      } catch (_) {
        // Falha silenciosa
      }
    }

    function postEventoRaw(path, payload) {
      return window.fetch(apiUrl + path, {
        method: "POST",
        keepalive: true,
        headers: {
          "Content-Type": "application/json",
          "X-Tenant-Key": tenantKey
        },
        body: JSON.stringify(payload)
      });
    }

    function drenarFilaOffline() {
      if (drainingQueue || !tenantKey || !apiUrl || typeof window.fetch !== "function") {
        return;
      }
      var fila = lerFilaOffline();
      if (fila.length === 0) {
        return;
      }
      drainingQueue = true;

      var processarProximo = function (restantes) {
        if (restantes.length === 0) {
          salvarFilaOffline([]);
          drainingQueue = false;
          return;
        }
        var atual = restantes[0];
        postEventoRaw(atual.endpoint, atual.payload)
          .then(function (resp) {
            if (resp && resp.status >= 200 && resp.status < 300) {
              var prox = restantes.slice(1);
              salvarFilaOffline(prox);
              processarProximo(prox);
              return;
            }
            if (resp && (resp.status === 400 || resp.status === 401)) {
              // Erro permanente: descarta item sem entrar em loop
              var proxDescarte = restantes.slice(1);
              salvarFilaOffline(proxDescarte);
              processarProximo(proxDescarte);
              return;
            }
            // 5xx / 429: mantém na fila e interrompe drenagem até próxima tentativa
            salvarFilaOffline(restantes);
            drainingQueue = false;
          })
          .catch(function () {
            salvarFilaOffline(restantes);
            drainingQueue = false;
          });
      };

      try {
        processarProximo(fila);
      } catch (_) {
        drainingQueue = false;
      }
    }

    function enviarEvento(path, payload) {
      if (!tenantKey || !apiUrl || typeof window.fetch !== "function") {
        return;
      }
      try {
        drenarFilaOffline();
        postEventoRaw(path, payload)
          .then(function (resp) {
            if (!resp) return;
            if (resp.status >= 200 && resp.status < 300) return;
            if (resp.status === 400 || resp.status === 401) return;
            if (resp.status === 429 || resp.status >= 500) {
              enfileirarOffline(path, payload);
            }
          })
          .catch(function () {
            enfileirarOffline(path, payload);
          });
      } catch (_) {
        // Falha silenciosa
      }
    }

    function trackBusca(termo, totalResultados, categoria) {
      try {
        var limpo = String(termo || "").trim().slice(0, 100);
        if (!limpo) return;

        var agora = Date.now();
        var rawLast = safeSessionGet(STORAGE_BUSCA_KEY);
        if (rawLast) {
          try {
            var last = JSON.parse(rawLast);
            if (last && last.termo === limpo.toLowerCase() && agora - last.ts < BUSCA_DEDUP_MS) {
              return;
            }
          } catch (_) {
            // ignora parse inválido
          }
        }
        safeSessionSet(STORAGE_BUSCA_KEY, JSON.stringify({ termo: limpo.toLowerCase(), ts: agora }));

        var qtd = Number(totalResultados);
        if (!isFinite(qtd) || qtd < 0) qtd = 0;

        var payload = {
          termo: limpo,
          resultados_encontrados: Math.floor(qtd)
        };
        if (categoria && String(categoria).trim()) {
          payload.categoria = String(categoria).trim().slice(0, 100);
        }

        enviarEvento("/eventos/busca", payload);
      } catch (_) {
        // Falha silenciosa
      }
    }

    function trackPedido(dados) {
      try {
        if (!dados || typeof dados !== "object") return;

        var externalId = String(dados.external_id || "").trim().slice(0, 120);
        if (!externalId) return;

        var dedupKey = STORAGE_PEDIDO_PREFIX + externalId;
        if (safeSessionGet(dedupKey) === "1") {
          return;
        }

        var valorCentavos;
        if (dados.valor_centavos !== undefined && dados.valor_centavos !== null) {
          valorCentavos = Math.round(Number(dados.valor_centavos));
        } else if (dados.valor !== undefined && dados.valor !== null) {
          valorCentavos = Math.round(Number(dados.valor) * 100);
        } else {
          return;
        }
        if (!isFinite(valorCentavos) || valorCentavos < 0) return;

        var quantidade = Math.floor(Number(dados.quantidade || 1));
        if (!isFinite(quantidade) || quantidade < 1) quantidade = 1;

        var cliente = String(dados.cliente || "Visitante").trim().slice(0, 150) || "Visitante";
        var produto = String(dados.produto || ("Pedido " + externalId)).trim().slice(0, 200);

        safeSessionSet(dedupKey, "1");
        enviarEvento("/eventos/pedido", {
          external_id: externalId,
          cliente: cliente,
          produto: produto,
          quantidade: quantidade,
          valor_centavos: valorCentavos
        });
      } catch (_) {
        // Falha silenciosa
      }
    }

    function lerContagemResultadosDOM() {
      if (!cfgResultsCount) return 0;
      try {
        var el = document.querySelector(cfgResultsCount);
        if (!el) return 0;
        var match = (el.textContent || "").match(/\d+/);
        return match ? parseInt(match[0], 10) : 0;
      } catch (_) {
        return 0;
      }
    }

    function capturarBuscaDaURL() {
      try {
        var params = new URLSearchParams(window.location.search || "");
        var chaves = cfgQueryParam
          ? cfgQueryParam.split(",").map(function (s) { return s.trim(); }).filter(Boolean)
          : ["q", "s", "termo", "query", "search"];

        for (var i = 0; i < chaves.length; i++) {
          var valor = params.get(chaves[i]);
          if (valor && valor.trim()) {
            trackBusca(valor, lerContagemResultadosDOM());
            break;
          }
        }
      } catch (_) {
        // Falha silenciosa
      }
    }

    function observarFormulariosBusca() {
      try {
        var formSelector = cfgSearchForm || 'form[role="search"], form[action*="search"], form[action*="busca"]';
        var inputSelector = cfgSearchInput || 'input[type="search"], input[name="q"], input[name="s"], input[name="termo"], input[name="query"], input[name="search"]';

        document.addEventListener("submit", function (event) {
          try {
            var form = event.target;
            if (!form || typeof form.matches !== "function") return;
            if (!form.matches(formSelector)) return;
            var input = form.querySelector(inputSelector);
            if (input && input.value && input.value.trim()) {
              trackBusca(input.value, 0);
            }
          } catch (_) {
            // Nunca bloquear o submit do formulário da loja
          }
        }, true);
      } catch (_) {
        // Falha silenciosa
      }
    }

    function processarItemDataLayer(item) {
      try {
        if (!item || typeof item !== "object") return;
        if (item.event !== "purchase") return;
        var ecom = item.ecommerce || {};
        var txId = ecom.transaction_id || item.transaction_id;
        if (!txId) return;

        var items = Array.isArray(ecom.items) ? ecom.items : [];
        var produto = items.length > 0 && (items[0].item_name || items[0].name)
          ? String(items[0].item_name || items[0].name)
          : "Pedido " + String(txId);
        var quantidade = items.length > 0 && items[0].quantity ? Number(items[0].quantity) : 1;
        var valor = ecom.value !== undefined ? Number(ecom.value) : Number(item.value || 0);

        trackPedido({
          external_id: String(txId),
          cliente: String(ecom.customer_name || item.customer_name || "Cliente Checkout"),
          produto: produto,
          quantidade: quantidade,
          valor: valor
        });
      } catch (_) {
        // Falha silenciosa
      }
    }

    function observarDataLayer() {
      if (!autoDataLayer) return;
      try {
        window.dataLayer = window.dataLayer || [];
        for (var i = 0; i < window.dataLayer.length; i++) {
          processarItemDataLayer(window.dataLayer[i]);
        }
        var originalPush = window.dataLayer.push;
        if (typeof originalPush === "function") {
          window.dataLayer.push = function () {
            for (var j = 0; j < arguments.length; j++) {
              processarItemDataLayer(arguments[j]);
            }
            return originalPush.apply(window.dataLayer, arguments);
          };
        }
      } catch (_) {
        // Falha silenciosa
      }
    }

    window.LojaSDK = {
      trackBusca: trackBusca,
      trackPedido: trackPedido
    };

    if (typeof window.addEventListener === "function") {
      window.addEventListener("online", function () {
        drenarFilaOffline();
      });
    }

    var iniciar = function () {
      drenarFilaOffline();
      capturarBuscaDaURL();
      observarFormulariosBusca();
      observarDataLayer();
    };

    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", iniciar);
    } else {
      iniciar();
    }
  } catch (_) {
    // Falha silenciosa global
  }
})(window, document);
