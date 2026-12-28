package org.example.composefixture

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.navigation.NavType
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent { Fixture() }
    }
}

@Composable
private fun Fixture() {
    var pulses by rememberSaveable { mutableIntStateOf(0) }
    val nav = rememberNavController()
    MaterialTheme {
        NavHost(navController = nav, startDestination = "home") {
            composable("home") {
                Scaffold { inset ->
                    Column(Modifier.padding(inset)) {
                        Text("Compose fixture")
                        Text("Pulsos: $pulses")
                        Button(onClick = { pulses += 1 }) {
                            Text("Incrementar estado")
                        }
                        LazyColumn {
                            items((1..20).toList()) { row ->
                                Text("Elemento $row")
                            }
                        }
                        Button(onClick = { nav.navigate("details/7") }) {
                            Text("Abrir detalle")
                        }
                    }
                }
            }
            composable(
                route = "details/{itemId}",
                arguments = listOf(navArgument("itemId") { type = NavType.IntType }),
            ) { entry ->
                Column {
                    Text("Detalle ${entry.arguments?.getInt("itemId")}")
                    Button(onClick = { nav.popBackStack() }) {
                        Text("Volver")
                    }
                }
            }
        }
    }
}
