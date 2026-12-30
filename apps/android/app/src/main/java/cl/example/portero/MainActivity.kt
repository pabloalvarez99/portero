package cl.example.portero

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.viewModels
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.IOException

class MainActivity : ComponentActivity() {
    private val vm: ResidentViewModel by viewModels()
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            MaterialTheme {
                Surface(Modifier.fillMaxSize()) { ProductScreen(vm) }
            }
        }
    }
}

data class UiState(
    val email: String = "operator@site.local",
    val password: String = "ChangeMe!23",
    val signedIn: Boolean = false,
    val status: String = "Inicie sesión para gestionar accesos",
    val invite: Invite? = null,
    val units: List<UnitEntry> = emptyList(),
    val busy: Boolean = false,
)

class ResidentViewModel : ViewModel() {
    private val api = Api()
    private val _ui = MutableStateFlow(UiState())
    val ui = _ui.asStateFlow()

    fun setEmail(v: String) { _ui.value = _ui.value.copy(email = v) }
    fun setPassword(v: String) { _ui.value = _ui.value.copy(password = v) }

    fun login() = run("Iniciando sesión…") {
        api.login(_ui.value.email, _ui.value.password)
        _ui.value = _ui.value.copy(signedIn = true, status = "Sesión activa")
    }

    fun unlock() = run("Abriendo puerta…") {
        door { api.unlock() }
        _ui.value = _ui.value.copy(status = "El equipo de la puerta confirmó la apertura: pruebe la puerta")
    }

    fun invite() = run("Emitiendo pase…") {
        val inv = api.createInvite()
        _ui.value = _ui.value.copy(invite = inv, status = "Pase visitante 30 min")
    }

    fun revoke() = run("Revocando…") {
        val jti = _ui.value.invite?.jti ?: return@run
        api.revoke(jti)
        _ui.value = _ui.value.copy(invite = null, status = "Pase revocado: el equipo de la puerta lo confirmó")
    }

    fun loadDirectory() = run("Directorio…") {
        val d = api.directory()
        _ui.value = _ui.value.copy(units = d, status = "Directorio opaco · ${d.size} unidades")
    }

    fun ringing() = run("Llamadas…") {
        val calls = api.ringing()
        val call = calls.firstOrNull { it.optString("status") == "ringing" }
        if (call != null) {
            door { api.answerCall(call.getString("id")) }
            _ui.value = _ui.value.copy(status = "Visita atendida: el equipo de la puerta confirmó la apertura")
        } else {
            _ui.value = _ui.value.copy(status = if (calls.isEmpty()) "Sin llamadas" else "Otra persona está abriendo a la visita. Usted no envió ninguna orden")
        }
    }

    /** A cut connection does not say whether the order reached the server. */
    private fun door(order: () -> Unit) = try {
        order()
    } catch (e: IOException) {
        error("No sabemos si la puerta se abrió: se cortó la conexión. Mire la puerta antes de volver a intentarlo")
    }

    private fun run(msg: String, block: () -> Unit) {
        viewModelScope.launch {
            _ui.value = _ui.value.copy(busy = true, status = msg)
            try {
                withContext(Dispatchers.IO) { block() }
            } catch (e: Exception) {
                _ui.value = _ui.value.copy(status = e.message ?: "error")
            } finally {
                _ui.value = _ui.value.copy(busy = false)
            }
        }
    }
}

@Composable
fun ProductScreen(vm: ResidentViewModel) {
    val s by vm.ui.collectAsState()
    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text("Acceso residencial", style = MaterialTheme.typography.headlineMedium)
        Text("Software de conserjería y control de acceso · v${BuildConfig.VERSION_NAME}", style = MaterialTheme.typography.bodySmall)
        if (!s.signedIn) {
            OutlinedTextField(s.email, vm::setEmail, label = { Text("Correo") }, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(
                s.password, vm::setPassword, label = { Text("Contraseña") },
                visualTransformation = PasswordVisualTransformation(),
                modifier = Modifier.fillMaxWidth(),
            )
            Button(onClick = { vm.login() }, enabled = !s.busy, modifier = Modifier.fillMaxWidth()) {
                Text("Entrar")
            }
        } else {
            Button(onClick = { vm.unlock() }, enabled = !s.busy, modifier = Modifier.fillMaxWidth()) {
                Text("Abrir puerta")
            }
            Button(onClick = { vm.invite() }, enabled = !s.busy, modifier = Modifier.fillMaxWidth()) {
                Text("Pase QR visitante")
            }
            OutlinedButton(onClick = { vm.revoke() }, enabled = !s.busy && s.invite != null, modifier = Modifier.fillMaxWidth()) {
                Text("Revocar pase")
            }
            OutlinedButton(onClick = { vm.loadDirectory() }, enabled = !s.busy, modifier = Modifier.fillMaxWidth()) {
                Text("Directorio del edificio")
            }
            Button(onClick = { vm.ringing() }, enabled = !s.busy, modifier = Modifier.fillMaxWidth()) {
                Text("Atender visita en el hall")
            }
        }
        Text(s.status)
        s.invite?.let { inv ->
            Text("Muestre el QR en el lector. El código no incluye nombre.")
            Image(
                bitmap = encodeQr(inv.compactJws).asImageBitmap(),
                contentDescription = "QR visitante",
                modifier = Modifier.fillMaxWidth().height(280.dp),
            )
        }
        s.units.forEach { Text("${it.label}  ·  ${it.token.take(8)}…") }
        Text("SaaS de software. Cerraduras, lectores e intercomunicadores se venden e instalan aparte.", style = MaterialTheme.typography.bodySmall)
    }
}
