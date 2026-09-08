id          = "aprovacao-pedido"
version     = "1.0"
specVersion = "0.8"
name        = "Aprovacao de Pedido"
start       = "VerificarCredito"
autoRetries = true

function "consultarCredito" {
  operation = "file://apis/credito.json#consultar"
}

function "notificarCliente" {
  operation = "file://apis/notificacao.json#enviar"
}

retry "exponencial" {
  delay       = "PT2S"
  maxAttempts = 3
  multiplier  = 2.0
}

error "servicoIndisponivel" {
  code        = "503"
  description = "Servico de credito fora do ar"
}

state "operation" "VerificarCredito" {
  action "consultar" {
    functionRef {
      refName   = "consultarCredito"
      arguments = { cpf = "$${ .cliente.cpf }" }
    }
    actionDataFilter {
      results     = "$${ {score: .score} }"
      toStateData = "$${ .credito }"
    }
    retryRef = "exponencial"
  }

  onErrors {
    errorRef   = "servicoIndisponivel"
    transition = "RecusarPedido"
  }

  transition = "DecidirAprovacao"
}

state "switch" "DecidirAprovacao" {
  dataCondition "scoreAlto" {
    condition  = "$${ .credito.score >= 700 }"
    transition = "AprovarPedido"
  }

  defaultCondition {
    transition = "RecusarPedido"
  }
}

state "operation" "AprovarPedido" {
  action "notificarAprovacao" {
    functionRef {
      refName   = "notificarCliente"
      arguments = { template = "aprovado", email = "$${ .cliente.email }" }
    }
  }
  end = true
}

state "operation" "RecusarPedido" {
  action "notificarRecusa" {
    functionRef {
      refName   = "notificarCliente"
      arguments = { template = "recusado", email = "$${ .cliente.email }" }
    }
  }
  end = true
}
